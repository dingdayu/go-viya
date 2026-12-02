package viya

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

func TestListAllFollowsPages(t *testing.T) {
	t.Parallel()

	var (
		mu       sync.Mutex
		requests []string
	)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		requests = append(requests, r.URL.RawQuery)
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("start") == "" {
			_, _ = w.Write([]byte(`{"count":3,"start":0,"limit":2,"items":[{"id":"job-1"},{"id":"job-2"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"count":3,"start":2,"limit":2,"items":[{"id":"job-3"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	var ids []string
	var iterErr error
	for job, err := range ListAll[BatchJob](t.Context(), client, "/batch/jobs", ListOptions{Limit: 2}) {
		if err != nil {
			iterErr = err
			break
		}
		ids = append(ids, job.ID)
	}
	if iterErr != nil {
		t.Fatalf("ListAll() error = %v", iterErr)
	}
	if got, want := len(ids), 3; got != want {
		t.Fatalf("items = %d (%v), want %d", got, ids, want)
	}
	mu.Lock()
	gotRequests := append([]string(nil), requests...)
	mu.Unlock()
	if got, want := len(gotRequests), 2; got != want {
		t.Fatalf("requests = %d (%v), want %d", got, gotRequests, want)
	}
	if gotRequests[1] != "limit=2&start=2" {
		t.Fatalf("second request query = %q, want limit=2&start=2", gotRequests[1])
	}
}

func TestListAllStopsOnError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"message":"unavailable"}`, http.StatusServiceUnavailable)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	var iterErr error
	for _, err := range ListAll[BatchJob](t.Context(), client, "/batch/jobs", ListOptions{}) {
		if err != nil {
			iterErr = err
			break
		}
	}
	if !IsServerError(iterErr) {
		t.Fatalf("ListAll() error = %v, want an HTTP 5xx error", iterErr)
	}
}

func TestListAllUsesServerEffectiveLimit(t *testing.T) {
	t.Parallel()

	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		start := r.URL.Query().Get("start")
		w.Header().Set("Content-Type", "application/json")
		if start == "" {
			if got, want := r.URL.Query().Get("limit"), "100"; got != want {
				t.Errorf("first limit = %q, want %q", got, want)
			}
			items := make([]string, 0, 50)
			for i := range 50 {
				items = append(items, fmt.Sprintf(`{"id":"job-%d"}`, i))
			}
			_, _ = w.Write([]byte(`{"count":60,"limit":50,"items":[` + strings.Join(items, ",") + `]}`))
			return
		}
		if got, want := r.URL.Query().Get("limit"), "50"; got != want {
			t.Errorf("second limit = %q, want the server effective limit %q", got, want)
		}
		items := make([]string, 0, 10)
		for i := 50; i < 60; i++ {
			items = append(items, fmt.Sprintf(`{"id":"job-%d"}`, i))
		}
		_, _ = w.Write([]byte(`{"count":60,"limit":50,"items":[` + strings.Join(items, ",") + `]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	var count int
	var iterErr error
	for _, err := range ListAll[BatchJob](t.Context(), client, "/batch/jobs", ListOptions{Limit: 100}) {
		if err != nil {
			iterErr = err
			break
		}
		count++
	}
	if iterErr != nil {
		t.Fatalf("ListAll() error = %v", iterErr)
	}
	if count != 60 {
		t.Fatalf("items = %d, want 60", count)
	}
	if got := requests.Load(); got != 2 {
		t.Fatalf("requests = %d, want 2", got)
	}
}

func TestListAllIsReusable(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("start") == "" {
			_, _ = w.Write([]byte(`{"count":3,"limit":2,"items":[{"id":"job-1"},{"id":"job-2"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"count":3,"limit":2,"items":[{"id":"job-3"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	seq := ListAll[BatchJob](t.Context(), client, "/batch/jobs", ListOptions{Limit: 2})
	for pass := 1; pass <= 2; pass++ {
		var count int
		var iterErr error
		for _, err := range seq {
			if err != nil {
				iterErr = err
				break
			}
			count++
		}
		if iterErr != nil {
			t.Fatalf("pass %d error = %v", pass, iterErr)
		}
		if count != 3 {
			t.Fatalf("pass %d items = %d, want 3", pass, count)
		}
	}
}
