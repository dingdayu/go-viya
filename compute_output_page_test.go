package viya

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestGetComputeJobLogPageUsesTypedCollectionPaging(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/compute/sessions/session 1/jobs/job 1/log"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("start"), "100"; got != want {
			t.Fatalf("start = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("limit"), "50"; got != want {
			t.Fatalf("limit = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":150,"start":100,"limit":50,"items":[{"type":"line","line":"last page WARNING: check"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	page, err := client.GetComputeJobLogPage(t.Context(), "session 1", "job 1", ListOptions{Start: 100, Limit: 50})
	if err != nil {
		t.Fatalf("GetComputeJobLogPage() error = %v", err)
	}
	if got, want := len(page.Items), 1; got != want {
		t.Fatalf("items = %d, want %d", got, want)
	}
	if got, want := page.Items[0].Line, "last page WARNING: check"; got != want {
		t.Fatalf("line = %q, want %q", got, want)
	}
	if got, want := page.Count, 150; got != want {
		t.Fatalf("count = %d, want %d", got, want)
	}
}
