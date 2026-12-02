package viya

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestTransportSpanErrorOmitsRequestURL(t *testing.T) {
	t.Parallel()

	transportErr := &url.Error{
		Op:  "Get",
		URL: "https://tenant.example.com/batch/jobs?token=secret",
		Err: errors.New("dial tcp: connection refused"),
	}
	got := transportSpanError("GetBatchJobInfo", transportErr)
	for _, marker := range []string{"tenant", "example.com", "token=", "https://"} {
		if strings.Contains(got.Error(), marker) {
			t.Fatalf("transportSpanError() = %q, must not contain %q", got, marker)
		}
	}
	if !strings.Contains(got.Error(), "GetBatchJobInfo") {
		t.Fatalf("transportSpanError() = %q, want operation name", got)
	}
}

func TestTransportSpanErrorCategory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		want string
	}{
		{name: "canceled", err: context.Canceled, want: "canceled"},
		{name: "deadline", err: context.DeadlineExceeded, want: "deadline exceeded"},
		{name: "other", err: errors.New("boom"), want: "request failed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := transportSpanError("Op", tt.err).Error(); !strings.Contains(got, tt.want) {
				t.Fatalf("transportSpanError() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestDoPreservesTransportErrorForCallers(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")
	client := NewClient(t.Context(),
		WithBaseURL(&url.URL{Scheme: "https", Host: "tenant.example.com"}),
		WithRoundTripper(errorRoundTripper{err: boom}),
	)

	_, err := client.GetBatchJobInfo(t.Context(), "job-1")
	if !errors.Is(err, boom) {
		t.Fatalf("error = %v, want wrapped transport error", err)
	}
}

type errorRoundTripper struct {
	err error
}

func (rt errorRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, rt.err
}
