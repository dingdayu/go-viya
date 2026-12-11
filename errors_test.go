package viya

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func requireAPIStatus(t *testing.T, err error, want int) {
	t.Helper()

	apiErr, ok := AsAPIError(err)
	if !ok {
		t.Fatalf("error = %T, want *APIError", err)
	}
	if apiErr.StatusCode != want {
		t.Fatalf("status code = %d, want %d (error: %v)", apiErr.StatusCode, want, err)
	}
}

func newErrorTestClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	return NewClient(t.Context(), WithBaseURL(u))
}

func TestAPIErrorFromSASErrorPayload(t *testing.T) {
	t.Parallel()

	client := newErrorTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodGet; got != want {
			t.Errorf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/batch/jobs/job 1"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", AcceptSASError)
		w.Header().Set("X-Request-ID", "req-123")
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{
			"version": 2,
			"httpStatusCode": 404,
			"message": "job not found",
			"details": ["job 1 does not exist"],
			"error": {"code": "notFound", "message": "job not found"}
		}`))
	})

	_, err := client.GetBatchJobInfo(t.Context(), "job 1")
	if err == nil {
		t.Fatal("GetBatchJobInfo() error = nil, want API error")
	}

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T, want *APIError", err)
	}
	if apiErr.Operation != "GetBatchJobInfo" {
		t.Errorf("Operation = %q, want %q", apiErr.Operation, "GetBatchJobInfo")
	}
	if apiErr.StatusCode != http.StatusNotFound {
		t.Errorf("StatusCode = %d, want %d", apiErr.StatusCode, http.StatusNotFound)
	}
	if apiErr.Code != "notFound" {
		t.Errorf("Code = %q, want %q", apiErr.Code, "notFound")
	}
	if apiErr.Message != "job not found" {
		t.Errorf("Message = %q, want %q", apiErr.Message, "job not found")
	}
	if len(apiErr.Details) != 1 || apiErr.Details[0] != "job 1 does not exist" {
		t.Errorf("Details = %#v, want job detail", apiErr.Details)
	}
	if apiErr.RequestID != "req-123" {
		t.Errorf("RequestID = %q, want %q", apiErr.RequestID, "req-123")
	}
	if len(apiErr.Body) == 0 {
		t.Error("Body = empty, want raw response body")
	}
	if !IsNotFound(err) {
		t.Error("IsNotFound() = false, want true")
	}
	if IsConflict(err) {
		t.Error("IsConflict() = true, want false")
	}
}

func TestAPIErrorParsesTopLevelSASErrorCode(t *testing.T) {
	t.Parallel()

	client := newErrorTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", AcceptSASError)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"errorCode":4001,"httpStatusCode":404,"message":"Not found"}`))
	})

	_, err := client.GetBatchJobInfo(t.Context(), "job-1")
	if err == nil {
		t.Fatal("GetBatchJobInfo() error = nil, want API error")
	}

	apiErr, ok := AsAPIError(err)
	if !ok {
		t.Fatalf("error = %T, want *APIError", err)
	}
	if apiErr.Code != "4001" {
		t.Errorf("Code = %q, want %q", apiErr.Code, "4001")
	}
	if apiErr.Message != "Not found" {
		t.Errorf("Message = %q, want %q", apiErr.Message, "Not found")
	}
	if !IsNotFound(err) {
		t.Errorf("IsNotFound() = false, err = %v", err)
	}
}

func TestAPIErrorUnauthorizedMatchesAuthFailure(t *testing.T) {
	t.Parallel()

	client := newErrorTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", AcceptSASError)
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"token expired","error":{"code":"unauthorized"}}`))
	})

	_, err := client.GetBatchServerInfo(t.Context(), "server-1")
	if err == nil {
		t.Fatal("GetBatchServerInfo() error = nil, want API error")
	}
	if !errors.Is(err, ErrViyaAuthFailed) {
		t.Fatalf("errors.Is(err, ErrViyaAuthFailed) = false, err = %v", err)
	}
	if !IsUnauthorized(err) {
		t.Fatalf("IsUnauthorized() = false, err = %v", err)
	}
}

func TestAPIErrorFromPlainTextWithRetryAfter(t *testing.T) {
	t.Parallel()

	client := newErrorTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "120")
		http.Error(w, "upstream unavailable", http.StatusServiceUnavailable)
	})

	_, err := client.GetBatchJobInfo(t.Context(), "job-1")
	if err == nil {
		t.Fatal("GetBatchJobInfo() error = nil, want API error")
	}

	apiErr, ok := AsAPIError(err)
	if !ok {
		t.Fatalf("error = %T, want *APIError", err)
	}
	if apiErr.Message != http.StatusText(http.StatusServiceUnavailable) {
		t.Errorf("Message = %q, want status text", apiErr.Message)
	}
	if !strings.Contains(string(apiErr.Body), "upstream unavailable") {
		t.Errorf("Body = %q, want the raw plain-text body", apiErr.Body)
	}
	if strings.Contains(err.Error(), "upstream unavailable") {
		t.Error("Error() contains the raw body, want a payload-free message")
	}
	if apiErr.RetryAfter != 2*time.Minute {
		t.Errorf("RetryAfter = %v, want 2m", apiErr.RetryAfter)
	}
	if !IsServerError(err) {
		t.Error("IsServerError() = false, want true")
	}
	if IsNotFound(err) {
		t.Error("IsNotFound() = true, want false")
	}
}

func TestDeleteBatchFileSetConflictIsTyped(t *testing.T) {
	t.Parallel()

	client := newErrorTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodDelete; got != want {
			t.Errorf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/batch/fileSets/fs 1"; got != want {
			t.Errorf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", AcceptSASError)
		w.WriteHeader(http.StatusConflict)
		_, _ = w.Write([]byte(`{"message":"file set is in use","error":{"code":"conflict"}}`))
	})

	err := client.DeleteBatchFileSet(t.Context(), "fs 1")
	if err == nil {
		t.Fatal("DeleteBatchFileSet() error = nil, want API error")
	}
	if !IsConflict(err) {
		t.Fatalf("IsConflict() = false, err = %v", err)
	}
	apiErr, ok := AsAPIError(err)
	if !ok || apiErr.Code != "conflict" {
		t.Fatalf("APIError = %+v, want code conflict", apiErr)
	}
}

func TestAPIErrorSummaryDoesNotContainBody(t *testing.T) {
	t.Parallel()

	apiErr := &APIError{
		Operation:  "GetThing",
		StatusCode: http.StatusInternalServerError,
		Message:    "details are available in Body",
		Body:       []byte("sensitive deployment payload"),
	}
	if got, want := apiErr.Summary(), "GetThing: HTTP 500"; got != want {
		t.Fatalf("Summary() = %q, want %q", got, want)
	}
	if strings.Contains(apiErr.spanError().Error(), "sensitive") {
		t.Fatalf("spanError() = %q, want a payload-free message", apiErr.spanError())
	}
}

func TestAPIErrorParsesBodyLargerThanRetainedLimit(t *testing.T) {
	t.Parallel()

	details := strings.Repeat("x", maxErrorBodyBytes+1024)
	client := newErrorTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", AcceptSASError)
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"too many values","details":["` + details + `"],"error":{"code":"tooMany"}}`))
	})

	_, err := client.GetBatchJobInfo(t.Context(), "job-1")
	if err == nil {
		t.Fatal("GetBatchJobInfo() error = nil, want API error")
	}

	apiErr, ok := AsAPIError(err)
	if !ok {
		t.Fatalf("error = %T, want *APIError", err)
	}
	if apiErr.Code != "tooMany" || apiErr.Message != "too many values" {
		t.Errorf("Code/Message = %q/%q, want parsed fields from the full body", apiErr.Code, apiErr.Message)
	}
	if len(apiErr.Details) != 1 || len(apiErr.Details[0]) != len(details) {
		t.Errorf("Details length = %d, want the full details payload", len(apiErr.Details))
	}
	if len(apiErr.Body) != maxErrorBodyBytes {
		t.Errorf("Body length = %d, want %d", len(apiErr.Body), maxErrorBodyBytes)
	}
}

func TestAPIErrorStatusHelpers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		status  int
		check   func(error) bool
		matches bool
	}{
		{status: http.StatusForbidden, check: IsForbidden, matches: true},
		{status: http.StatusTooManyRequests, check: IsRateLimited, matches: true},
		{status: http.StatusNotFound, check: IsForbidden, matches: false},
	}

	for _, tt := range tests {
		err := &APIError{StatusCode: tt.status}
		if got := tt.check(err); got != tt.matches {
			t.Errorf("status %d helper = %v, want %v", tt.status, got, tt.matches)
		}
	}
}
