package viya

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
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

func TestComputeBoundedContentLimitExtremes(t *testing.T) {
	t.Parallel()
	const body = "abcd"
	for _, tc := range []struct {
		name      string
		maxBytes  int64
		chunked   bool
		wantBody  string
		wantErr   error
		wantRead  int64
		wantTotal int64
	}{
		{"max int64 without content length", math.MaxInt64, true, body, nil, 4, 4},
		{"exact limit", 4, true, body, nil, 4, 4},
		{"over by one", 3, true, "", ErrContentTooLarge, 4, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/octet-stream")
				_, _ = w.Write([]byte(body))
				if tc.chunked {
					if flusher, ok := w.(http.Flusher); ok {
						flusher.Flush()
					}
				}
			}))
			result, err := client.GetComputeFileContentBounded(context.Background(), "s", "/tmp/file", tc.maxBytes)
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("error = %v, want nil", err)
				}
				if string(result.Content) != tc.wantBody || !result.Complete || result.BytesRead != tc.wantRead || result.ContentLength != -1 {
					t.Fatalf("result = %+v content=%q", result, result.Content)
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if result.Complete || result.BytesRead != tc.wantRead || result.ContentLength != -1 || string(result.Content) != "" {
				t.Fatalf("result = %+v, want incomplete over-limit read", result)
			}
		})
	}
}

func TestComputeStreamingDownloadIntegrity(t *testing.T) {
	t.Parallel()
	t.Run("success", func(t *testing.T) {
		t.Parallel()
		client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got, want := r.RequestURI, "/compute/sessions/session-1/files/~fs~tmp~fs~table.rtf/content"; got != want {
				t.Fatalf("request URI = %q, want %q", got, want)
			}
			w.Header().Set("Content-Type", "application/rtf")
			w.Header().Set("ETag", `"rtf-1"`)
			_, _ = w.Write([]byte("{\\rtf1 ok}"))
		}))
		var out bytes.Buffer
		result, err := client.DownloadComputeFileToLimited(context.Background(), "session-1", "/tmp/table.rtf", &out, 1024)
		if err != nil {
			t.Fatalf("DownloadComputeFileToLimited() error = %v", err)
		}
		if out.String() != "{\\rtf1 ok}" || result.BytesWritten != 10 || result.BytesRead != 10 || !result.Complete || result.Integrity != ContentComplete {
			t.Fatalf("result = %+v out=%q", result, out.String())
		}
		if result.ContentType != "application/rtf" || result.ContentLength != 10 || result.ETag != `"rtf-1"` {
			t.Fatalf("metadata = %+v", result.ContentInfo)
		}
	})

	t.Run("over limit writes at most limit and is incomplete", func(t *testing.T) {
		t.Parallel()
		client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("0123456789"))
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		}))
		var out bytes.Buffer
		result, err := client.DownloadComputeFileToLimited(context.Background(), "s", "/tmp/file", &out, 4)
		if !errors.Is(err, ErrContentTooLarge) {
			t.Fatalf("error = %v, want ErrContentTooLarge", err)
		}
		if out.String() != "0123" || result.BytesWritten != 4 || result.Complete || result.Integrity == ContentComplete {
			t.Fatalf("result = %+v out=%q", result, out.String())
		}
	})

	t.Run("truncated body is incomplete", func(t *testing.T) {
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
			_, _ = fmt.Fprint(buf, "HTTP/1.1 200 OK\r\nContent-Type: application/octet-stream\r\nContent-Length: 10\r\n\r\nshort")
			_ = buf.Flush()
			_ = conn.Close()
		}))
		var out bytes.Buffer
		result, err := client.DownloadComputeFileToLimited(context.Background(), "s", "/tmp/file", &out, 1024)
		if !errors.Is(err, ErrContentTruncated) {
			t.Fatalf("error = %v, want ErrContentTruncated", err)
		}
		if out.String() != "short" || result.BytesWritten != 5 || result.Complete || result.Integrity == ContentComplete {
			t.Fatalf("result = %+v out=%q", result, out.String())
		}
	})

	t.Run("writer failure is not complete", func(t *testing.T) {
		t.Parallel()
		client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("0123456789"))
		}))
		w := &failingWriter{limit: 3}
		result, err := client.DownloadComputeFileToLimited(context.Background(), "s", "/tmp/file", w, 1024)
		if err == nil {
			t.Fatal("error = nil, want writer failure")
		}
		if result.BytesWritten != 3 || result.Complete || result.Integrity == ContentComplete {
			t.Fatalf("result = %+v, want partial writer failure", result)
		}
	})

	t.Run("range rejected before writing", func(t *testing.T) {
		t.Parallel()
		client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Range", "bytes 0-3/10")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("part"))
		}))
		var out bytes.Buffer
		result, err := client.DownloadComputeFileToLimited(context.Background(), "s", "/tmp/file", &out, 1024)
		if !errors.Is(err, ErrUnexpectedPartialContent) {
			t.Fatalf("error = %v, want ErrUnexpectedPartialContent", err)
		}
		if out.Len() != 0 || result.BytesWritten != 0 || result.Complete || result.ContentRange == "" {
			t.Fatalf("result = %+v out=%q", result, out.String())
		}
	})

	t.Run("fileref streaming path", func(t *testing.T) {
		t.Parallel()
		client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got, want := r.RequestURI, "/compute/sessions/session-1/filerefs/MYREF/content"; got != want {
				t.Fatalf("request URI = %q, want %q", got, want)
			}
			_, _ = w.Write([]byte("ref-data"))
		}))
		var out bytes.Buffer
		result, err := client.DownloadComputeFilerefToLimited(context.Background(), "session-1", "MYREF", &out, 1024)
		if err != nil || out.String() != "ref-data" || !result.Complete || result.BytesWritten != 8 {
			t.Fatalf("result = %+v out=%q err=%v", result, out.String(), err)
		}
	})
}

type failingWriter struct {
	limit int
	wrote int
}

func (w *failingWriter) Write(p []byte) (int, error) {
	if w.wrote >= w.limit {
		return 0, errors.New("disk full")
	}
	remaining := w.limit - w.wrote
	if len(p) > remaining {
		n, _ := io.Discard.Write(p[:remaining])
		w.wrote += n
		return n, errors.New("disk full")
	}
	w.wrote += len(p)
	return len(p), nil
}

func TestComputeFilePropertiesPreservesParentNameAndFullPathDeployments(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name       string
		body       string
		wantPath   string
		wantName   string
		wantExpand string
	}{
		{
			name:       "parent directory plus file name",
			body:       `{"version":1,"isDirectory":false,"readOnly":true,"name":"report.pdf","path":"/pubdata/demo/out","size":12}`,
			wantPath:   "/pubdata/demo/out",
			wantName:   "report.pdf",
			wantExpand: "true",
		},
		{
			name:       "complete file path",
			body:       `{"version":1,"isDirectory":false,"readOnly":true,"name":"report.pdf","path":"/pubdata/demo/out/report.pdf","size":12}`,
			wantPath:   "/pubdata/demo/out/report.pdf",
			wantName:   "report.pdf",
			wantExpand: "true",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.URL.Query().Get("expandPath"); got != tc.wantExpand {
					t.Fatalf("expandPath = %q, want %q", got, tc.wantExpand)
				}
				if got, want := r.RequestURI, "/compute/sessions/s1/files/~fs~pubdata~fs~demo~fs~out~fs~report.pdf?expandPath=true"; got != want {
					t.Fatalf("request URI = %q, want %q", got, want)
				}
				w.Header().Set("Content-Type", "application/vnd.sas.compute.file.properties+json")
				_, _ = w.Write([]byte(tc.body))
			}))
			props, err := client.GetComputeFileProperties(context.Background(), "s1", "/pubdata/demo/out/report.pdf", ComputeFilePropertiesOptions{ExpandPath: true})
			if err != nil {
				t.Fatalf("GetComputeFileProperties() error = %v", err)
			}
			if props.Path != tc.wantPath || props.Name != tc.wantName || props.Size != 12 || props.IsDirectory || !props.ReadOnly {
				t.Fatalf("props = %+v", props)
			}
		})
	}
}

func TestComputeFileContentBoundedWorksForParentNameAndFullPathProperties(t *testing.T) {
	t.Parallel()
	content := []byte("%PDF-1.4\nstartxref\n0\n%%EOF\n")
	for _, tc := range []struct {
		name string
		body string
	}{
		{"parent-name", `{"version":1,"isDirectory":false,"name":"report.pdf","path":"/pubdata/demo/out","size":27}`},
		{"full-path", `{"version":1,"isDirectory":false,"name":"report.pdf","path":"/pubdata/demo/out/report.pdf","size":27}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			requests := 0
			client := newComputeFileContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests++
				switch {
				case strings.HasSuffix(r.URL.Path, "/content"):
					w.Header().Set("Content-Type", "application/pdf")
					_, _ = w.Write(content)
				default:
					w.Header().Set("Content-Type", "application/vnd.sas.compute.file.properties+json")
					_, _ = w.Write([]byte(tc.body))
				}
			}))
			props, err := client.GetComputeFileProperties(context.Background(), "s1", "/pubdata/demo/out/report.pdf")
			if err != nil {
				t.Fatalf("properties error = %v", err)
			}
			if props.Path != "/pubdata/demo/out" && props.Path != "/pubdata/demo/out/report.pdf" {
				t.Fatalf("props = %+v", props)
			}
			read, err := client.GetComputeFileContentBounded(context.Background(), "s1", "/pubdata/demo/out/report.pdf", 1024)
			if err != nil {
				t.Fatalf("content error = %v", err)
			}
			if !read.Complete || string(read.Content) != string(content) || read.BytesRead != int64(len(content)) {
				t.Fatalf("content = %+v", read)
			}
			if requests != 2 {
				t.Fatalf("requests = %d, want 2", requests)
			}
		})
	}
}
