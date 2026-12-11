package viya_test

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	viya "github.com/dingdayu/go-viya"
)

func newTestClient(t *testing.T, handler http.Handler) *viya.Client {
	t.Helper()

	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client, err := viya.New(viya.WithBaseURL(u))
	if err != nil {
		t.Fatalf("viya.New() error = %v", err)
	}
	return client
}

func TestBlackBoxNewAndList(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"id":"ctx-1","name":"SAS Studio"}]}`))
	}))

	contexts, err := client.GetBatchContexts(t.Context())
	if err != nil {
		t.Fatalf("GetBatchContexts() error = %v", err)
	}
	if got, want := contexts.Count, 1; got != want {
		t.Fatalf("Count = %d, want %d", got, want)
	}
	if got, want := contexts.Items[0].Name, "SAS Studio"; got != want {
		t.Fatalf("Name = %q, want %q", got, want)
	}
}

func TestBlackBoxAPIError(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", viya.AcceptSASError)
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"batch context not found","error":{"code":"notFound"}}`))
	}))

	_, err := client.GetBatchContextByName(t.Context(), "missing")
	if err == nil {
		t.Fatal("GetBatchContextByName() error = nil, want API error")
	}
	if !viya.IsNotFound(err) {
		t.Fatalf("IsNotFound() = false, err = %v", err)
	}

	var apiErr *viya.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error = %T, want *viya.APIError", err)
	}
	if got, want := apiErr.Code, "notFound"; got != want {
		t.Fatalf("Code = %q, want %q", got, want)
	}
	if got, want := apiErr.Message, "batch context not found"; got != want {
		t.Fatalf("Message = %q, want %q", got, want)
	}
}

func TestBlackBoxListAll(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Query().Get("start") == "" {
			_, _ = w.Write([]byte(`{"count":2,"limit":1,"items":[{"id":"job-1"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"count":2,"limit":1,"items":[{"id":"job-2"}]}`))
	}))

	var ids []string
	for job, err := range viya.ListAll[viya.BatchJob](context.Background(), client, "/batch/jobs", viya.ListOptions{Limit: 1}) {
		if err != nil {
			t.Fatalf("ListAll() error = %v", err)
		}
		ids = append(ids, job.ID)
	}
	if len(ids) != 2 || ids[0] != "job-1" || ids[1] != "job-2" {
		t.Fatalf("ids = %v, want [job-1 job-2]", ids)
	}
}

func TestBlackBoxStreamingDownload(t *testing.T) {
	t.Parallel()

	client := newTestClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("streamed content"))
	}))

	var out bytes.Buffer
	if err := client.DownloadFileTo(t.Context(), "file-1", &out); err != nil {
		t.Fatalf("DownloadFileTo() error = %v", err)
	}
	if got, want := out.String(), "streamed content"; got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}
