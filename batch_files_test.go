package viya

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestUploadBatchFileFromReaderSendsFileContent(t *testing.T) {
	const body = "data _null_; put 'hello'; run;"

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodPut; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.RequestURI, "/batch/fileSets/file%20set%201/files/program%20one.sas"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Accept"), "application/vnd.sas.error+json"; got != want {
			t.Fatalf("Accept = %q, want %q", got, want)
		}
		if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/octet-stream") {
			t.Fatalf("Content-Type = %q, want application/octet-stream", got)
		}

		gotBody, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read request body: %v", err)
		}
		if got := string(gotBody); got != body {
			t.Fatalf("body = %q, want %q", got, body)
		}

		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	err = client.UploadBatchFileFromReader(t.Context(), "file set 1", "program one.sas", strings.NewReader(body))
	if err != nil {
		t.Fatalf("UploadBatchFileFromReader() error = %v", err)
	}
}

func TestUploadBatchFileFromReaderReturnsStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"missing file set"}`, http.StatusNotFound)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	err = client.UploadBatchFileFromReader(t.Context(), "file-set-1", "program.sas", strings.NewReader("body"))
	if err == nil {
		t.Fatal("UploadBatchFileFromReader() error = nil, want error")
	}
	requireAPIStatus(t, err, http.StatusNotFound)
}

func TestDownloadBatchFileToStreamsContent(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.RequestURI, "/batch/fileSets/fs%201/files/program.sas"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}
		_, _ = w.Write([]byte("batch stream"))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	var out bytes.Buffer
	if err := client.DownloadBatchFileTo(t.Context(), "fs 1", "program.sas", &out); err != nil {
		t.Fatalf("DownloadBatchFileTo() error = %v", err)
	}
	if got, want := out.String(), "batch stream"; got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}
