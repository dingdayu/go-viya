package viya

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestIdentityFacadeGroupsList(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/identities/groups"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"id":"group-1","name":"Admins"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	groups, err := client.Identity.Groups.List(t.Context())
	if err != nil {
		t.Fatalf("Identity.Groups.List() error = %v", err)
	}
	if len(groups.Items) != 1 || groups.Items[0].Name != "Admins" {
		t.Fatalf("Items = %#v, want Admins", groups.Items)
	}
}

func TestFilesFacadeGet(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/files/files/file-1"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"file-1","name":"report.pdf"}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	file, err := client.Files.Get(t.Context(), "file-1")
	if err != nil {
		t.Fatalf("Files.Get() error = %v", err)
	}
	if got, want := file.Name, "report.pdf"; got != want {
		t.Fatalf("Name = %q, want %q", got, want)
	}
}

func TestJobExecutionFacadeList(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/jobExecution/jobs"; got != want {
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

	jobs, err := client.JobExecution.List(t.Context(), ListOptions{})
	if err != nil {
		t.Fatalf("JobExecution.List() error = %v", err)
	}
	if len(jobs.Items) != 1 || jobs.Items[0].ID != "job-1" {
		t.Fatalf("Items = %#v, want job-1", jobs.Items)
	}
}
