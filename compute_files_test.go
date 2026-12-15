package viya

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func newComputeFileContractClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := New(WithBaseURL(base))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestGetComputeFilePropertiesEncodesPathAndDecodes(t *testing.T) {
	t.Parallel()
	client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodGet; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.RequestURI, "/compute/sessions/s%201/files/~fs~tmp~fs~dir~fs~a%20b%23%3F.log?expandPath=true"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Accept"), AcceptComputeFileProperties; got != want {
			t.Fatalf("Accept = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/vnd.sas.compute.file.properties+json")
		w.Header().Set("ETag", `"file-v1"`)
		_, _ = w.Write([]byte(`{"version":1,"isDirectory":false,"readOnly":true,"name":"a b#?.log","path":"/tmp/dir/a b#?.log","size":42,"links":[{"rel":"self","href":"/x"}]}`))
	}))

	props, err := client.GetComputeFileProperties(context.Background(), "s 1", "/tmp/dir/a b#?.log", ComputeFilePropertiesOptions{ExpandPath: true})
	if err != nil {
		t.Fatalf("GetComputeFileProperties() error = %v", err)
	}
	if props.Name != "a b#?.log" || props.Path != "/tmp/dir/a b#?.log" || props.Size != 42 || !props.ReadOnly || props.IsDirectory {
		t.Fatalf("props = %+v", props)
	}
	if props.ETag != `"file-v1"` || len(props.Links) != 1 {
		t.Fatalf("props metadata = %+v", props)
	}
}

func TestGetComputeFilerefInfoAndValidation(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if got, want := r.RequestURI, "/compute/sessions/session-1/filerefs/MYREF"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Accept"), AcceptComputeFileref; got != want {
			t.Fatalf("Accept = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/vnd.sas.compute.fileref+json")
		_, _ = w.Write([]byte(`{"version":2,"accessMethod":"DISK","isDirectory":false,"name":"MYREF","fileName":"out.log","fileSize":9,"id":"ref-1","filePath":"/tmp/out.log"}`))
	}))
	ref, err := client.GetComputeFilerefInfo(context.Background(), "session-1", "MYREF")
	if err != nil {
		t.Fatalf("GetComputeFilerefInfo() error = %v", err)
	}
	if ref.ID != "ref-1" || ref.FilePath != "/tmp/out.log" || ref.FileName != "out.log" || ref.FileSize != 9 {
		t.Fatalf("ref = %+v", ref)
	}
	if _, err := client.GetComputeFilerefInfo(context.Background(), "session-1", "TOO-LONG-REF"); err == nil {
		t.Fatal("GetComputeFilerefInfo(long) error = nil, want validation error")
	}
	if calls.Load() != 1 {
		t.Fatalf("calls = %d, want 1 (long fileref rejected before request)", calls.Load())
	}
}

func TestComputeFileContentBoundedPreservesMetadata(t *testing.T) {
	t.Parallel()
	client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.RequestURI, "/compute/sessions/session-1/files/~fs~tmp~fs~report%20file.txt/content"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}
		if got := r.Header.Get("Accept"); !strings.Contains(got, "*/*") || !strings.Contains(got, AcceptSASError) {
			t.Fatalf("Accept = %q, want */* and SAS error", got)
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("ETag", `W/"content-1"`)
		_, _ = w.Write([]byte("compute file bytes"))
	}))
	result, err := client.GetComputeFileContentBounded(context.Background(), "session-1", "/tmp/report file.txt", 1024)
	if err != nil {
		t.Fatalf("GetComputeFileContentBounded() error = %v", err)
	}
	if string(result.Content) != "compute file bytes" {
		t.Fatalf("Content = %q", result.Content)
	}
	if result.ContentType != "text/plain; charset=utf-8" || result.ContentLength != int64(len("compute file bytes")) || result.BytesRead != int64(len("compute file bytes")) {
		t.Fatalf("ContentInfo = %+v", result.ContentInfo)
	}
	if !result.Complete || result.Integrity != ContentComplete || result.ETag != `W/"content-1"` || result.ContentRange != "" {
		t.Fatalf("ContentInfo = %+v", result.ContentInfo)
	}
}

func TestComputeFilerefContentBoundedAndMediaTypePreserved(t *testing.T) {
	t.Parallel()
	client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.RequestURI, "/compute/sessions/session-1/filerefs/MYREF/content"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>file content</html>"))
	}))
	result, err := client.GetComputeFilerefContentBounded(context.Background(), "session-1", "MYREF", 1024)
	if err != nil {
		t.Fatalf("GetComputeFilerefContentBounded() error = %v", err)
	}
	if result.ContentType != "text/html" || string(result.Content) != "<html>file content</html>" || !result.Complete {
		t.Fatalf("result = %+v", result)
	}
}

func TestComputeFileContentRejectsPartialTruncatedAndOverLimit(t *testing.T) {
	t.Parallel()
	t.Run("partial 206", func(t *testing.T) {
		t.Parallel()
		client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Range", "bytes 0-3/10")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("part"))
		}))
		result, err := client.GetComputeFileContentBounded(context.Background(), "s", "/tmp/file", 1024)
		if !errors.Is(err, ErrUnexpectedPartialContent) {
			t.Fatalf("error = %v, want ErrUnexpectedPartialContent", err)
		}
		if result.Complete || result.ContentRange != "bytes 0-3/10" || result.Content != nil {
			t.Fatalf("result = %+v, want partial metadata", result)
		}
	})

	t.Run("partial 200 content-range", func(t *testing.T) {
		t.Parallel()
		client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Range", "bytes 0-3/10")
			_, _ = w.Write([]byte("part"))
		}))
		if _, err := client.GetComputeFileContentBounded(context.Background(), "s", "/tmp/file", 1024); !errors.Is(err, ErrUnexpectedPartialContent) {
			t.Fatalf("error = %v, want ErrUnexpectedPartialContent", err)
		}
	})

	t.Run("truncated", func(t *testing.T) {
		t.Parallel()
		client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hj, ok := w.(http.Hijacker)
			if !ok {
				t.Fatal("response writer does not support hijacking")
			}
			conn, buf, err := hj.Hijack()
			if err != nil {
				t.Fatal(err)
			}
			_, _ = fmt.Fprint(buf, "HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nContent-Length: 12\r\n\r\nshort")
			_ = buf.Flush()
			_ = conn.Close()
		}))
		result, err := client.GetComputeFileContentBounded(context.Background(), "s", "/tmp/file", 1024)
		if !errors.Is(err, ErrContentTruncated) {
			t.Fatalf("error = %v, want ErrContentTruncated", err)
		}
		if result.Complete || result.Content != nil {
			t.Fatalf("result = %+v, want incomplete read", result)
		}
	})

	t.Run("over limit", func(t *testing.T) {
		t.Parallel()
		client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("0123456789"))
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}))
		result, err := client.GetComputeFileContentBounded(context.Background(), "s", "/tmp/file", 4)
		if !errors.Is(err, ErrContentTooLarge) {
			t.Fatalf("error = %v, want ErrContentTooLarge", err)
		}
		if result.Complete || result.BytesRead != 5 || result.ContentLength != -1 || result.Content != nil {
			t.Fatalf("result = %+v, want over-limit metadata", result)
		}
	})
}

func TestComputeFileErrorsClassifyNotFoundForbiddenUnsupported(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		status int
		check  func(error) bool
	}{
		{"not found", http.StatusNotFound, IsNotFound},
		{"forbidden", http.StatusForbidden, IsForbidden},
		{"method not allowed", http.StatusMethodNotAllowed, IsUnsupported},
		{"unsupported media type", http.StatusUnsupportedMediaType, IsUnsupported},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", AcceptSASError)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(`{"message":"nope","httpStatusCode":` + fmt.Sprint(tc.status) + `}`))
			}))
			_, err := client.GetComputeFileContentBounded(context.Background(), "s", "/tmp/file", 1024)
			if err == nil || !tc.check(err) {
				t.Fatalf("error = %v, status %d, check failed", err, tc.status)
			}
			if tc.status >= 405 && !errors.Is(err, ErrUnsupported) {
				t.Fatalf("error = %v, want errors.Is ErrUnsupported", err)
			}
			requireAPIStatus(t, err, tc.status)
		})
	}
}

func TestComputeFileContextCancellation(t *testing.T) {
	t.Parallel()
	t.Run("before request", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusOK)
		}))
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := client.GetComputeFileContentBounded(ctx, "s", "/tmp/file", 1024); !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
		if calls.Load() != 0 {
			t.Fatalf("calls = %d, want 0", calls.Load())
		}
	})

	t.Run("during body read", func(t *testing.T) {
		t.Parallel()
		started := make(chan struct{})
		client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("partial"))
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
			close(started)
			<-r.Context().Done()
		}))
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			<-started
			time.Sleep(10 * time.Millisecond)
			cancel()
		}()
		_, err := client.GetComputeFileContentBounded(ctx, "s", "/tmp/file", 1024)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
	})
}

func TestComputeFileValidationBeforeRequest(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusOK)
	}))
	if _, err := client.GetComputeFileProperties(context.Background(), "", "/tmp/file"); err == nil {
		t.Fatal("missing session error = nil")
	}
	if _, err := client.GetComputeFileProperties(context.Background(), "s", ""); err == nil {
		t.Fatal("missing path error = nil")
	}
	if _, err := client.GetComputeFileContentBounded(context.Background(), "s", "/tmp/file", 0); err == nil {
		t.Fatal("zero limit error = nil")
	}
	if _, err := client.GetComputeFilerefContentBounded(context.Background(), "s", "REF", 0); err == nil {
		t.Fatal("zero limit error = nil")
	}
	if calls.Load() != 0 {
		t.Fatalf("calls = %d, want 0", calls.Load())
	}
}
