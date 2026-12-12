package viya

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestCASFacadeLibGet(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/casManagement/servers/server-1/caslibs/Public"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"Public"}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	lib, err := client.CAS.Libs.Get(t.Context(), "server-1", "Public")
	if err != nil {
		t.Fatalf("CAS.Libs.Get() error = %v", err)
	}
	if got, want := lib.Name, "Public"; got != want {
		t.Fatalf("Name = %q, want %q", got, want)
	}
}

func TestReportsFacadeList(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/reports/reports"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"id":"report-1","name":"Sales"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	reports, err := client.Reports.List(t.Context(), ListOptions{})
	if err != nil {
		t.Fatalf("Reports.List() error = %v", err)
	}
	if len(reports.Items) != 1 || reports.Items[0].Name != "Sales" {
		t.Fatalf("Items = %#v, want Sales", reports.Items)
	}
}

func TestModelsFacadeProjectGet(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/mlPipelineAutomation/projects/project-1"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"project-1","name":"Churn"}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	project, err := client.Models.Projects.Get(t.Context(), "project-1")
	if err != nil {
		t.Fatalf("Models.Projects.Get() error = %v", err)
	}
	if got, want := project.Name, "Churn"; got != want {
		t.Fatalf("Name = %q, want %q", got, want)
	}
}
