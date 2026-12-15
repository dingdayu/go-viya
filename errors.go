package viya

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dingdayu/go-viya/internal/rest"
)

const maxErrorBodyBytes = 4096

// ErrUnsafeLink is returned when a server-provided hypermedia link points
// outside the configured Viya origin, contains user info, or uses a method the
// client will not send with authentication.
var ErrUnsafeLink = errors.New("viya: unsafe hypermedia link")

// APIError describes a non-2xx response returned by a SAS Viya REST service.
//
// Errors from endpoint helpers are returned as *APIError. Use errors.As to
// inspect the status code, SAS error code, details, or request ID, or use the
// IsNotFound, IsConflict, IsUnauthorized, IsForbidden, IsRateLimited, and
// IsServerError helpers.
type APIError struct {
	// Operation is the library operation that failed, such as "GetBatchJobInfo".
	Operation string
	// StatusCode is the HTTP status code returned by SAS Viya.
	StatusCode int
	// Code is the SAS error code, when the response provides one.
	Code string
	// Message is the most useful message from the SAS error payload.
	Message string
	// Details contains the SAS error details, when provided.
	Details []string
	// RequestID is the server request ID, when the deployment returns one.
	RequestID string
	// RetryAfter is the parsed Retry-After delay, when the server provides one.
	RetryAfter time.Duration
	// Body is a truncated copy of the raw response body. It may contain
	// deployment data and is intentionally excluded from Error().
	Body []byte
}

// Error returns a short, non-sensitive description of the failed request.
func (e *APIError) Error() string {
	if e == nil {
		return "viya: <nil API error>"
	}
	if e.Message != "" {
		return fmt.Sprintf("viya: %s: HTTP %d: %s", e.Operation, e.StatusCode, e.Message)
	}
	return fmt.Sprintf("viya: %s: HTTP %d %s", e.Operation, e.StatusCode, http.StatusText(e.StatusCode))
}

// Summary returns a compact description suitable for span status messages.
func (e *APIError) Summary() string {
	if e == nil {
		return "viya API error"
	}
	return fmt.Sprintf("%s: HTTP %d", e.Operation, e.StatusCode)
}

// spanError returns a payload-free error for OpenTelemetry exception events.
// The full message and body remain available on the returned *APIError, but
// must not be copied into traces or logs by default.
func (e *APIError) spanError() error {
	return errors.New(e.Summary())
}

// Is reports whether target matches the error. A 401 response matches
// ErrViyaAuthFailed so callers can keep one authentication check. HTTP 405,
// 406, 415, and 501 match ErrUnsupported.
func (e *APIError) Is(target error) bool {
	if e == nil {
		return false
	}
	if target == ErrViyaAuthFailed && e.StatusCode == http.StatusUnauthorized {
		return true
	}
	if target == ErrUnsupported {
		switch e.StatusCode {
		case http.StatusMethodNotAllowed, http.StatusNotAcceptable, http.StatusUnsupportedMediaType, http.StatusNotImplemented:
			return true
		}
	}
	return false
}

// AsAPIError extracts an *APIError from err.
func AsAPIError(err error) (*APIError, bool) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		return apiErr, true
	}
	return nil, false
}

// IsNotFound reports whether err is an HTTP 404 response.
func IsNotFound(err error) bool { return statusCodeIs(err, http.StatusNotFound) }

// IsConflict reports whether err is an HTTP 409 response.
func IsConflict(err error) bool { return statusCodeIs(err, http.StatusConflict) }

// IsUnauthorized reports whether err is an HTTP 401 response.
func IsUnauthorized(err error) bool { return statusCodeIs(err, http.StatusUnauthorized) }

// IsForbidden reports whether err is an HTTP 403 response.
func IsForbidden(err error) bool { return statusCodeIs(err, http.StatusForbidden) }

// IsRateLimited reports whether err is an HTTP 429 response.
func IsRateLimited(err error) bool { return statusCodeIs(err, http.StatusTooManyRequests) }

// IsUnsupported reports whether err indicates that the operation or media type
// is not supported by the deployment (HTTP 405, 406, 415, or 501).
func IsUnsupported(err error) bool { return errors.Is(err, ErrUnsupported) }

// IsServerError reports whether err is an HTTP 5xx response.
func IsServerError(err error) bool {
	apiErr, ok := AsAPIError(err)
	return ok && apiErr.StatusCode >= http.StatusInternalServerError
}

func statusCodeIs(err error, code int) bool {
	apiErr, ok := AsAPIError(err)
	return ok && apiErr.StatusCode == code
}

func newAPIError(operation string, resp *rest.Response) *APIError {
	if resp == nil {
		return &APIError{Operation: operation}
	}

	apiErr := &APIError{
		Operation:  operation,
		StatusCode: resp.StatusCode(),
		RequestID:  responseRequestID(resp.Header()),
		RetryAfter: parseRetryAfter(resp.Header().Get("Retry-After")),
	}
	body := resp.Bytes()
	if len(body) == 0 && !resp.IsRead && resp.Body != nil {
		// Raw streaming requests disable Resty's auto-parse; read a bounded
		// error body so callers still get structured API errors.
		body, _ = io.ReadAll(io.LimitReader(resp.Body, maxErrorBodyBytes+1))
		_ = resp.Body.Close()
	}
	stored := body
	if len(stored) > maxErrorBodyBytes {
		stored = stored[:maxErrorBodyBytes]
	}
	apiErr.Body = append([]byte(nil), stored...)
	apiErr.populateFromBody(body)

	return apiErr
}

func (e *APIError) populateFromBody(body []byte) {
	var sasErr ErrorResponse
	if len(body) > 0 && json.Unmarshal(body, &sasErr) == nil {
		e.Message = strings.TrimSpace(sasErr.Message)
		e.Details = sasErr.Details
		if sasErr.ErrorCode != nil {
			e.Code = strconv.FormatInt(*sasErr.ErrorCode, 10)
		}
		if sasErr.ErrorInfo != nil {
			if e.Code == "" {
				e.Code = strings.TrimSpace(sasErr.ErrorInfo.Code)
			}
			if e.Message == "" {
				e.Message = strings.TrimSpace(sasErr.ErrorInfo.Message)
			}
		}
	}

	if e.Message == "" {
		// Do not copy the raw response body into Message. It may contain
		// deployment data, and Error() is commonly written to logs. Callers
		// that need the raw payload can inspect Body explicitly.
		e.Message = http.StatusText(e.StatusCode)
	}
	if e.Message == "" {
		e.Message = fmt.Sprintf("HTTP %d", e.StatusCode)
	}
	if len(e.Message) > 512 {
		e.Message = e.Message[:512]
	}
}

func responseRequestID(header http.Header) string {
	return firstHeader(header, "X-Request-ID", "X-SAS-Request-ID", "SAS-Request-ID")
}

func firstHeader(header http.Header, names ...string) string {
	for _, name := range names {
		if value := strings.TrimSpace(header.Get(name)); value != "" {
			return value
		}
	}
	return ""
}

func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if delay := time.Until(when); delay > 0 {
			return delay
		}
	}
	return 0
}
