package viya

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTimeoutDefaultsAndOverrides(t *testing.T) {
	t.Parallel()

	baseURL := &url.URL{Scheme: "https", Host: "viya.example.com"}

	tests := []struct {
		name string
		opts []Option
		want time.Duration
	}{
		{name: "default", want: defaultTimeout},
		{name: "override", opts: []Option{WithTimeout(5 * time.Second)}, want: 5 * time.Second},
		{name: "disabled", opts: []Option{WithTimeout(0)}, want: 0},
		{name: "negative is disabled", opts: []Option{WithTimeout(-time.Second)}, want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			opts := append([]Option{WithBaseURL(baseURL)}, tt.opts...)
			client := NewClient(t.Context(), opts...)
			if got := client.rest.Timeout(); got != tt.want {
				t.Fatalf("Timeout() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWithTimeoutAppliesWhenContextHasDeadline(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u), WithTimeout(10*time.Millisecond))

	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()

	start := time.Now()
	_, err = client.GetBatchContexts(ctx)
	if err == nil {
		t.Fatal("GetBatchContexts() error = nil, want timeout")
	}
	var netErr net.Error
	if !errors.As(err, &netErr) || !netErr.Timeout() {
		t.Fatalf("error = %v, want a net.Error timeout", err)
	}
	if elapsed := time.Since(start); elapsed > 80*time.Millisecond {
		t.Fatalf("request took %v, want the configured timeout to win over the context deadline", elapsed)
	}
}

func TestOptionsAreSafeToReuse(t *testing.T) {
	t.Parallel()

	baseURL := &url.URL{Scheme: "https", Host: "viya.example.com"}
	timeoutOpt := WithTimeout(-time.Second)
	retryOpt := WithRetry(-1)

	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client := NewClient(t.Context(), WithBaseURL(baseURL), timeoutOpt, retryOpt)
			if client.timeout != 0 {
				t.Errorf("timeout = %v, want 0", client.timeout)
			}
		}()
	}
	wg.Wait()
}

func TestWithTimeoutCancelsRequest(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	}))
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u), WithTimeout(20*time.Millisecond))

	start := time.Now()
	_, err = client.GetBatchContexts(t.Context())
	if err == nil {
		t.Fatal("GetBatchContexts() error = nil, want timeout")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("request took %v, want it to stop near the configured timeout", elapsed)
	}
}

func TestWithRetryRetriesIdempotentRequest(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if calls.Add(1) < 3 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"version":1,"items":[]}`))
	}))
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u), WithRetry(2))

	resp, err := client.GetBatchContexts(t.Context())
	if err != nil {
		t.Fatalf("GetBatchContexts() error = %v", err)
	}
	if got, want := calls.Load(), int32(3); got != want {
		t.Fatalf("requests = %d, want %d", got, want)
	}
	if resp.Count != 0 {
		t.Fatalf("Count = %d, want 0", resp.Count)
	}
}

func TestWithRetryDoesNotRetryPost(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u), WithRetry(2))

	_, err = client.CreateBatchJob(t.Context(), SubmitBatchJobRequest{
		FileSetID:      "fs-1",
		SASProgramName: "program.sas",
		Version:        1,
		LauncherOptions: LauncherOptions{
			BatchContextID: "context-1",
		},
	})
	if err == nil {
		t.Fatal("CreateBatchJob() error = nil, want API error")
	}
	if !IsServerError(err) {
		t.Fatalf("error = %v, want an HTTP 5xx error", err)
	}
	if got, want := calls.Load(), int32(1); got != want {
		t.Fatalf("requests = %d, want %d (POST must not be retried)", got, want)
	}
}

func TestClose(t *testing.T) {
	t.Parallel()

	client := NewClient(t.Context(), WithBaseURL(&url.URL{Scheme: "https", Host: "viya.example.com"}))
	if err := client.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
}
