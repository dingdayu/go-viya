package viya

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestGetBatchFileSetsList(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodGet; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/batch/fileSets"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Accept"), AcceptCollection; got != want {
			t.Fatalf("Accept = %q, want %q", got, want)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"id":"fs-1","contextId":"ctx-1"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	sets, err := client.GetBatchFileSetsList(t.Context())
	if err != nil {
		t.Fatalf("GetBatchFileSetsList() error = %v", err)
	}
	if got, want := sets.Count, 1; got != want {
		t.Fatalf("Count = %d, want %d", got, want)
	}
	if len(sets.Items) != 1 || sets.Items[0].ID != "fs-1" {
		t.Fatalf("Items = %#v, want fs-1", sets.Items)
	}
}

func TestGetBatchFileSetsInfo(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/batch/fileSets/fs 1"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"fs 1","contextId":"ctx-1"}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	set, err := client.GetBatchFileSetsInfo(t.Context(), "fs 1")
	if err != nil {
		t.Fatalf("GetBatchFileSetsInfo() error = %v", err)
	}
	if got, want := set.ID, "fs 1"; got != want {
		t.Fatalf("ID = %q, want %q", got, want)
	}
}

func TestCreateBatchFileSet(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodPost; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if got, want := body["contextId"], "ctx-1"; got != want {
			t.Fatalf("contextId = %v, want %v", got, want)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"fs-1","contextId":"ctx-1"}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	set, err := client.CreateBatchFileSet(t.Context(), "ctx-1")
	if err != nil {
		t.Fatalf("CreateBatchFileSet() error = %v", err)
	}
	if got, want := set.ID, "fs-1"; got != want {
		t.Fatalf("ID = %q, want %q", got, want)
	}
}

func TestDeleteBatchFileSet(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodDelete; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/batch/fileSets/fs 1"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	if err := client.DeleteBatchFileSet(t.Context(), "fs 1"); err != nil {
		t.Fatalf("DeleteBatchFileSet() error = %v", err)
	}
}
