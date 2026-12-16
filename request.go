package viya

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/dingdayu/go-viya/internal/rest"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// RequestOption configures a single API request.
type RequestOption func(*requestOptions)

type requestOptions struct {
	ifMatch string
}

// WithIfMatch sets the If-Match header for a state-changing request.
func WithIfMatch(etag string) RequestOption {
	return func(o *requestOptions) {
		o.ifMatch = etag
	}
}

func applyRequestOptions(opts []RequestOption) requestOptions {
	var options requestOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}
	return options
}

// apiCall describes one SAS Viya REST request.
type apiCall struct {
	method      string
	path        string
	accept      string
	body        any
	result      any
	contentType string
	ifMatch     string
	headers     map[string]string
	query       map[string]string
	multipart   *multipartUpload
	rawBody     bool
	noRedirect  bool
	noRetry     bool
}

type multipartUpload struct {
	fields      map[string]string
	field       string
	fileName    string
	contentType string
	reader      io.Reader
}

// do executes an API call and applies the shared request behavior: media type
// negotiation, status handling, structured errors, and OpenTelemetry spans.
func (c *Client) do(ctx context.Context, operation string, in apiCall) (*rest.Response, error) {
	ctx, span := c.tracer.Start(ctx, operation)
	defer span.End()

	req := rest.Request{
		Method:      in.method,
		Path:        in.path,
		Accept:      in.accept,
		ContentType: in.contentType,
		IfMatch:     in.ifMatch,
		Body:        in.body,
		Result:      in.result,
		Headers:     in.headers,
		Query:       in.query,
		RawBody:     in.rawBody,
		NoRedirect:  in.noRedirect,
		NoRetry:     in.noRetry,
	}
	if in.multipart != nil {
		req.Multipart = &rest.Multipart{
			Fields:      in.multipart.fields,
			Field:       in.multipart.field,
			FileName:    in.multipart.fileName,
			ContentType: in.multipart.contentType,
			Reader:      in.multipart.reader,
		}
	}

	resp, err := c.rest.Do(ctx, req)
	if err != nil {
		if resp != nil && resp.RawResponse != nil && !resp.IsStatusSuccess() {
			apiErr := newAPIError(operation, resp)
			span.RecordError(apiErr.spanError())
			span.SetStatus(codes.Error, apiErr.Summary())
			if c.logger != nil {
				attrs := []any{"operation", operation, "status", apiErr.StatusCode}
				if apiErr.Code != "" {
					attrs = append(attrs, "code", apiErr.Code)
				}
				if apiErr.RequestID != "" {
					attrs = append(attrs, "request_id", apiErr.RequestID)
				}
				c.logger.DebugContext(ctx, "viya request failed", attrs...)
			}
			return resp, apiErr
		}
		safeErr := transportSpanError(operation, err)
		span.RecordError(safeErr)
		span.SetStatus(codes.Error, operation)
		if c.logger != nil {
			c.logger.DebugContext(ctx, "viya request failed",
				"operation", operation,
				"error", safeErr.Error(),
			)
		}
		return resp, fmt.Errorf("viya: %s: %w", operation, err)
	}

	span.SetAttributes(
		attribute.String("http.request.method", in.method),
		attribute.Int("http.response.status_code", resp.StatusCode()),
		attribute.String("sas.operation", operation),
	)

	if !resp.IsStatusSuccess() && (!in.noRedirect || resp.StatusCode() != http.StatusSeeOther) {
		apiErr := newAPIError(operation, resp)
		span.RecordError(apiErr.spanError())
		span.SetStatus(codes.Error, apiErr.Summary())
		if c.logger != nil {
			attrs := []any{"operation", operation, "status", apiErr.StatusCode}
			if apiErr.Code != "" {
				attrs = append(attrs, "code", apiErr.Code)
			}
			if apiErr.RequestID != "" {
				attrs = append(attrs, "request_id", apiErr.RequestID)
			}
			c.logger.DebugContext(ctx, "viya request failed", attrs...)
		}
		return resp, apiErr
	}

	return resp, nil
}

// transportSpanError returns a payload-free error for OpenTelemetry exception
// events. Transport errors from net/http carry the full request URL, which can
// contain tenant hostnames, paths, and query values.
func transportSpanError(operation string, err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("viya: %s: canceled", operation)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("viya: %s: deadline exceeded", operation)
	default:
		return fmt.Errorf("viya: %s: request failed", operation)
	}
}

// apiPath formats a path and escapes each dynamic segment.
func (c *Client) apiPath(format string, args ...any) string {
	if len(args) == 0 {
		return format
	}
	escaped := make([]any, len(args))
	for i, arg := range args {
		escaped[i] = url.PathEscape(fmt.Sprint(arg))
	}
	return fmt.Sprintf(format, escaped...)
}

func firstListOptions(opts []ListOptions) ListOptions {
	if len(opts) == 0 {
		return ListOptions{}
	}
	return opts[0]
}

func listQuery(opts ListOptions) map[string]string {
	query := make(map[string]string, 2)
	if opts.Start > 0 {
		query["start"] = strconv.Itoa(opts.Start)
	}
	if opts.Limit > 0 {
		query["limit"] = strconv.Itoa(opts.Limit)
	}
	return query
}

func requireNonEmpty(parameter, value string) error {
	if strings.TrimSpace(value) == "" {
		return &InvalidParameterError{Parameter: parameter, Reason: "must not be empty"}
	}
	return nil
}
