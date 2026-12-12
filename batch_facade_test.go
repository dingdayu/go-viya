package viya

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestBatchFacadeJobsList(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/batch/jobs"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"id":"job-1","state":"completed"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	jobs, err := client.Batch.Jobs.List(t.Context())
	if err != nil {
		t.Fatalf("Batch.Jobs.List() error = %v", err)
	}
	if len(jobs.Items) != 1 || jobs.Items[0].ID != "job-1" {
		t.Fatalf("Items = %#v, want job-1", jobs.Items)
	}
}

func TestBatchFacadeFilesList(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/batch/fileSets/fs-1/files"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":0,"items":[]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	if _, err := client.Batch.Files.List(t.Context(), "fs-1"); err != nil {
		t.Fatalf("Batch.Files.List() error = %v", err)
	}
}
