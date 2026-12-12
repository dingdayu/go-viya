package rest

import (
	"errors"
	"net/http"
	"testing"
	"time"

	resty "resty.dev/v3"
)

func TestRetryableStatus(t *testing.T) {
	t.Parallel()

	tests := map[int]bool{
		http.StatusTooManyRequests:     true,
		http.StatusBadGateway:          true,
		http.StatusServiceUnavailable:  true,
		http.StatusGatewayTimeout:      true,
		http.StatusInternalServerError: false,
		http.StatusNotFound:            false,
	}

	for status, want := range tests {
		res := &resty.Response{RawResponse: &http.Response{StatusCode: status}}
		if got := retryableStatus(res, nil); got != want {
			t.Errorf("retryableStatus(%d) = %v, want %v", status, got, want)
		}
	}
	if retryableStatus(nil, errors.New("boom")) {
		t.Error("retryableStatus(nil) = true, want false")
	}
}

func TestRetryDelay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		status     int
		retryAfter string
		attempt    int
		want       time.Duration
	}{
		{name: "retry after on 502", status: http.StatusBadGateway, retryAfter: "2", attempt: 1, want: 2 * time.Second},
		{name: "retry after on 504", status: http.StatusGatewayTimeout, retryAfter: "1", attempt: 1, want: time.Second},
		{name: "first attempt", status: http.StatusServiceUnavailable, attempt: 1, want: retryBaseDelay},
		{name: "second attempt", status: http.StatusServiceUnavailable, attempt: 2, want: 2 * retryBaseDelay},
		{name: "capped", status: http.StatusServiceUnavailable, attempt: 10, want: retryMaxDelay},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			raw := &http.Response{StatusCode: tt.status, Header: http.Header{}}
			if tt.retryAfter != "" {
				raw.Header.Set("Retry-After", tt.retryAfter)
			}
			res := &resty.Response{RawResponse: raw, Request: &resty.Request{Attempt: tt.attempt}}

			got, err := retryDelay(res, nil)
			if err != nil {
				t.Fatalf("retryDelay() error = %v", err)
			}
			if got != tt.want {
				t.Fatalf("retryDelay() = %v, want %v", got, tt.want)
			}
		})
	}

	if got, _ := retryDelay(nil, errors.New("boom")); got != retryBaseDelay {
		t.Fatalf("retryDelay(nil) = %v, want %v", got, retryBaseDelay)
	}
}
