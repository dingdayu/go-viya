package viya

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestComputeOutputPageCountPresence(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, body string
		count      int
		present    bool
		null       bool
	}{
		{"omitted", `{"items":[{"line":"note"}]}`, 0, false, false},
		{"null", `{"count": null, "items":[{"line":"note"}]}`, 0, true, true},
		{"zero", `{"count":0,"items":[{"line":"note"}]}`, 0, true, false},
		{"positive", `{"count":3,"items":[{"line":"note"}]}`, 3, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			u, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			client := NewClient(t.Context(), WithBaseURL(u))
			for _, get := range []func(context.Context, string, string, ListOptions) (ComputeOutputPage, error){
				client.GetComputeJobLogPageWithMetadata, client.GetComputeJobListingPageWithMetadata,
			} {
				page, err := get(t.Context(), "session", "job", ListOptions{})
				if err != nil || page.Count != tc.count || page.CountPresent != tc.present || page.CountNull != tc.null || len(page.Items) != 1 {
					t.Fatalf("page = %+v, err = %v; want count %d, present %t, null %t, and one item", page, err, tc.count, tc.present, tc.null)
				}
			}
		})
	}
}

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
