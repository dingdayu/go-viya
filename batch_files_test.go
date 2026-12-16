package viya

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestBatchFullDownloadsRejectPartialResponse(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name         string
		status       int
		contentRange string
	}{
		{"206 without range header", http.StatusPartialContent, ""},
		{"200 with range header", http.StatusOK, "bytes 0-6/20"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.contentRange != "" {
					w.Header().Set("Content-Range", tc.contentRange)
				}
				w.Header().Set("Content-Length", "7")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte("partial"))
			}))
			defer server.Close()
			u, err := url.Parse(server.URL)
			if err != nil {
				t.Fatal(err)
			}
			client := NewClient(t.Context(), WithBaseURL(u))
			if body, err := client.DownloadBatchFile(t.Context(), "fs", "file"); err == nil || body != nil {
				t.Fatalf("DownloadBatchFile returned %q, %v", body, err)
			}
			var out bytes.Buffer
			if err := client.DownloadBatchFileTo(t.Context(), "fs", "file", &out); err == nil || out.Len() != 0 {
				t.Fatalf("DownloadBatchFileTo wrote %q, error %v", out.Bytes(), err)
			}
			if result, err := client.DownloadBatchFileToLimited(t.Context(), "fs", "file", &out, 100); err == nil || out.Len() != 0 || result.BytesWritten != 0 {
				t.Fatalf("DownloadBatchFileToLimited wrote %q, result %+v, error %v", out.Bytes(), result, err)
			}
		})
	}
}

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

func TestGetBatchFiles(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/batch/fileSets/fs 1/files"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"name":"program.sas","fileSetId":"fs 1"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	files, err := client.GetBatchFiles(t.Context(), "fs 1")
	if err != nil {
		t.Fatalf("GetBatchFiles() error = %v", err)
	}
	if len(files.Items) != 1 || files.Items[0].Name != "program.sas" {
		t.Fatalf("Items = %#v, want program.sas", files.Items)
	}
}

func TestGetBatchFileInfo(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/batch/fileSets/fs 1/files/program.sas"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"name":"program.sas","size":12}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	file, err := client.GetBatchFileInfo(t.Context(), "fs 1", "program.sas")
	if err != nil {
		t.Fatalf("GetBatchFileInfo() error = %v", err)
	}
	if got, want := file.Size, int64(12); got != want {
		t.Fatalf("Size = %d, want %d", got, want)
	}
}

func TestDownloadBatchFile(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/batch/fileSets/fs 1/files/program.sas"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		_, _ = w.Write([]byte("program"))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	content, err := client.DownloadBatchFile(t.Context(), "fs 1", "program.sas")
	if err != nil {
		t.Fatalf("DownloadBatchFile() error = %v", err)
	}
	if got, want := string(content), "program"; got != want {
		t.Fatalf("content = %q, want %q", got, want)
	}
}

func TestUploadBatchFile(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodPut; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatalf("read body: %v", err)
		}
		if got, want := string(body), "program"; got != want {
			t.Fatalf("body = %q, want %q", got, want)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	if err := client.UploadBatchFile(t.Context(), "fs 1", "program.sas", []byte("program")); err != nil {
		t.Fatalf("UploadBatchFile() error = %v", err)
	}
}

func TestDownloadBatchFileToLimitedIntegrityMetadata(t *testing.T) {
	t.Parallel()
	t.Run("complete", func(t *testing.T) {
		t.Parallel()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/pdf")
			w.Header().Set("ETag", `"pdf-1"`)
			_, _ = w.Write([]byte("abcdef"))
		}))
		defer server.Close()
		u, _ := url.Parse(server.URL)
		client := NewClient(t.Context(), WithBaseURL(u))
		var out bytes.Buffer
		result, err := client.DownloadBatchFileToLimited(t.Context(), "fs", "file.pdf", &out, 6)
		if err != nil {
			t.Fatalf("DownloadBatchFileToLimited() error = %v", err)
		}
		if out.String() != "abcdef" || result.BytesWritten != 6 || !result.Complete || result.Integrity != ContentComplete || result.ETag != `"pdf-1"` {
			t.Fatalf("result = %+v out=%q", result, out.String())
		}
	})

	t.Run("over limit sentinel", func(t *testing.T) {
		t.Parallel()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte("abcdef"))
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}))
		defer server.Close()
		u, _ := url.Parse(server.URL)
		client := NewClient(t.Context(), WithBaseURL(u))
		var out bytes.Buffer
		result, err := client.DownloadBatchFileToLimited(t.Context(), "fs", "file.pdf", &out, 3)
		if !errors.Is(err, ErrContentTooLarge) {
			t.Fatalf("error = %v, want ErrContentTooLarge", err)
		}
		if out.Len() != 3 || result.BytesWritten != 3 || result.Complete {
			t.Fatalf("result = %+v out=%q", result, out.String())
		}
	})
}
