package viya

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestComputeFacadeJobsList(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/compute/sessions/session-1/jobs"; got != want {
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

	jobs, err := client.Compute.Jobs.List(t.Context(), "session-1")
	if err != nil {
		t.Fatalf("Compute.Jobs.List() error = %v", err)
	}
	if len(jobs.Items) != 1 || jobs.Items[0].ID != "job-1" {
		t.Fatalf("Items = %#v, want job-1", jobs.Items)
	}
}

func TestComputeFacadeSessionState(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/compute/sessions/session-1/state"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("idle\n"))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	state, err := client.Compute.Sessions.State(t.Context(), "session-1")
	if err != nil {
		t.Fatalf("Compute.Sessions.State() error = %v", err)
	}
	if got, want := state, "idle"; got != want {
		t.Fatalf("state = %q, want %q", got, want)
	}
}
