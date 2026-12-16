package viya

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func newLogContractClient(t *testing.T, handler http.Handler) *Client {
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

func TestJobLogReadsFilesResourceAndMarksComplete(t *testing.T) {
	t.Parallel()
	client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobExecution/jobs/job-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"/files/files/log-1"}`))
		case "/files/files/log-1/content":
			if got, want := r.Method, http.MethodGet; got != want {
				t.Fatalf("method = %q, want %q", got, want)
			}
			if got := r.Header.Get("Accept"); !strings.Contains(got, "text/plain") {
				t.Fatalf("Accept = %q, want text/plain", got)
			}
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("ETag", `W/"log-1"`)
			_, _ = w.Write([]byte("NOTE: hello\n"))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
		}
	}))

	info, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 1024)
	if err != nil {
		t.Fatalf("GetJobExecutionJobLogInfoBounded() error = %v", err)
	}
	if !info.Available || info.Status != JobLogAvailable || !info.Complete {
		t.Fatalf("info = %+v, want available complete log", info)
	}
	if info.Content != "NOTE: hello\n" || info.ContentType != "text/plain; charset=utf-8" || info.BytesRead != int64(len("NOTE: hello\n")) {
		t.Fatalf("info content metadata = %+v", info)
	}
	if info.ContentLength != int64(len("NOTE: hello\n")) || info.ETag != `W/"log-1"` {
		t.Fatalf("info length/etag = %+v", info)
	}
	if !strings.HasSuffix(info.ResolvedTarget, "/files/files/log-1/content") {
		t.Fatalf("ResolvedTarget = %q, want /content suffix", info.ResolvedTarget)
	}
}

func TestJobLogDirectProviderContentLinkIsNotRewritten(t *testing.T) {
	t.Parallel()
	client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobExecution/jobs/job-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"/compute/sessions/s/jobs/j/log"}`))
		case "/compute/sessions/s/jobs/j/log":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("provider log"))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
		}
	}))

	info, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 1024)
	if err != nil {
		t.Fatalf("GetJobExecutionJobLogInfoBounded() error = %v", err)
	}
	if !info.Available || info.Content != "provider log" {
		t.Fatalf("info = %+v, want provider log without appended /content", info)
	}
}

func TestJobLogAlreadyContentFilesLinkIsNotDoubleSuffixed(t *testing.T) {
	t.Parallel()
	client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobExecution/jobs/job-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","links":[{"rel":"log","method":"GET","href":"/files/files/log-1/content"}]}`))
		case "/files/files/log-1/content":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("already content"))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
		}
	}))

	info, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 1024)
	if err != nil || !info.Available || info.Content != "already content" {
		t.Fatalf("info = %+v, err = %v", info, err)
	}
}

func TestJobLogLinkFallbackAppendsContentAndHonorsMethod(t *testing.T) {
	t.Parallel()
	t.Run("get link", func(t *testing.T) {
		t.Parallel()
		client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/jobExecution/jobs/job-1":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","links":[{"rel":"log","method":"GET","href":"/files/files/log-link"}]}`))
			case "/files/files/log-link/content":
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte("linked log"))
			default:
				t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
			}
		}))
		info, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 1024)
		if err != nil || info.Content != "linked log" {
			t.Fatalf("info = %+v, err = %v", info, err)
		}
	})

	t.Run("unsafe method", func(t *testing.T) {
		t.Parallel()
		client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/jobExecution/jobs/job-1" {
				t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","links":[{"rel":"log","method":"POST","href":"/files/files/log-link"}]}`))
		}))
		_, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 1024)
		if !errors.Is(err, ErrUnsafeLink) {
			t.Fatalf("error = %v, want ErrUnsafeLink", err)
		}
	})
}

func TestJobLogRejectsHTMLAndJSONErrorDocuments(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name        string
		contentType string
		body        string
	}{
		{"html login", "text/html; charset=utf-8", `<!doctype html><html><body>Sign in</body></html>`},
		{"html mislabeled", "application/octet-stream", `<html><body>Sign in</body></html>`},
		{"sas error json", "application/json", `{"httpStatusCode":401,"message":"login required","version":2}`},
		{"json error message", "application/json", `{"message":"access denied"}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/jobExecution/jobs/job-1":
					w.Header().Set("Content-Type", "application/json")
					_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"/files/files/log-1"}`))
				case "/files/files/log-1/content":
					w.Header().Set("Content-Type", tc.contentType)
					_, _ = w.Write([]byte(tc.body))
				default:
					t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
				}
			}))
			info, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 1024)
			if !errors.Is(err, ErrUnexpectedContent) {
				t.Fatalf("error = %v, want ErrUnexpectedContent", err)
			}
			if info.Available || info.Status != JobLogUnexpectedContent || info.Content != "" {
				t.Fatalf("info = %+v, want rejected HTML/error document", info)
			}
		})
	}
}

func TestJobLogRejectsPartialTruncatedAndOverLimit(t *testing.T) {
	t.Parallel()
	t.Run("206", func(t *testing.T) {
		t.Parallel()
		client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/jobExecution/jobs/job-1":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"/files/files/log-1"}`))
			case "/files/files/log-1/content":
				w.Header().Set("Content-Type", "text/plain")
				w.Header().Set("Content-Range", "bytes 0-3/10")
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write([]byte("part"))
			default:
				t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
			}
		}))
		info, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 1024)
		if !errors.Is(err, ErrUnexpectedPartialContent) {
			t.Fatalf("error = %v, want ErrUnexpectedPartialContent", err)
		}
		if info.Status != JobLogPartial || info.Complete || info.ContentRange == "" {
			t.Fatalf("info = %+v, want partial metadata", info)
		}
	})

	t.Run("200 with content range", func(t *testing.T) {
		t.Parallel()
		client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/jobExecution/jobs/job-1":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"/files/files/log-1"}`))
			case "/files/files/log-1/content":
				w.Header().Set("Content-Type", "text/plain")
				w.Header().Set("Content-Range", "bytes 0-3/10")
				_, _ = w.Write([]byte("part"))
			default:
				t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
			}
		}))
		_, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 1024)
		if !errors.Is(err, ErrUnexpectedPartialContent) {
			t.Fatalf("error = %v, want ErrUnexpectedPartialContent", err)
		}
	})

	t.Run("truncated", func(t *testing.T) {
		t.Parallel()
		client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/jobExecution/jobs/job-1":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"/files/files/log-1"}`))
			case "/files/files/log-1/content":
				hj, ok := w.(http.Hijacker)
				if !ok {
					t.Fatal("response writer does not support hijacking")
				}
				conn, buf, err := hj.Hijack()
				if err != nil {
					t.Fatal(err)
				}
				_, _ = fmt.Fprint(buf, "HTTP/1.1 200 OK\r\nContent-Type: text/plain\r\nContent-Length: 10\r\n\r\nshort")
				_ = buf.Flush()
				_ = conn.Close()
			default:
				t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
			}
		}))
		info, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 1024)
		if !errors.Is(err, ErrContentTruncated) {
			t.Fatalf("error = %v, want ErrContentTruncated", err)
		}
		if info.Status != JobLogPartial || info.Complete || info.Content != "" {
			t.Fatalf("info = %+v, want partial truncated metadata", info)
		}
	})

	t.Run("over limit", func(t *testing.T) {
		t.Parallel()
		client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/jobExecution/jobs/job-1":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"/files/files/log-1"}`))
			case "/files/files/log-1/content":
				w.Header().Set("Content-Type", "text/plain")
				_, _ = w.Write([]byte("0123456789abcdefghij"))
				if flusher, ok := w.(http.Flusher); ok {
					flusher.Flush()
				}
			default:
				t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
			}
		}))
		info, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 5)
		if !errors.Is(err, ErrContentTooLarge) {
			t.Fatalf("error = %v, want ErrContentTooLarge", err)
		}
		if info.Status != JobLogTooLarge || info.Complete || info.BytesRead <= 5 || info.Content != "" {
			t.Fatalf("info = %+v, want over-limit metadata", info)
		}
	})
}

func TestJobLogClassifiesEmptyMissingNotGeneratedAndPermission(t *testing.T) {
	t.Parallel()
	client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobExecution/jobs/job-running":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-running","state":"running"}`))
		case "/jobExecution/jobs/job-completed":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-completed","state":"completed"}`))
		case "/jobExecution/jobs/job-gone":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-gone","state":"completed","logLocation":"/files/files/gone"}`))
		case "/files/files/gone/content":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"not found"}`))
		case "/jobExecution/jobs/job-empty":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-empty","state":"completed","logLocation":"/files/files/empty"}`))
		case "/files/files/empty/content":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte(""))
		case "/jobExecution/jobs/job-forbidden":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-forbidden","state":"completed","logLocation":"/files/files/forbidden"}`))
		case "/files/files/forbidden/content":
			w.Header().Set("Content-Type", AcceptSASError)
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"message":"denied"}`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
		}
	}))

	running, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-running", 1024)
	if err != nil || running.Available || running.Status != JobLogNotGenerated {
		t.Fatalf("running = %+v, err = %v", running, err)
	}
	completed, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-completed", 1024)
	if err != nil || completed.Available || completed.Status != JobLogUnavailable {
		t.Fatalf("completed no location = %+v, err = %v", completed, err)
	}
	gone, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-gone", 1024)
	if err != nil || gone.Available || gone.Status != JobLogMissing {
		t.Fatalf("gone = %+v, err = %v", gone, err)
	}
	empty, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-empty", 1024)
	if err != nil || !empty.Available || empty.Status != JobLogEmpty || !empty.Complete || empty.Content != "" {
		t.Fatalf("empty = %+v, err = %v", empty, err)
	}
	forbidden, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-forbidden", 1024)
	if !IsForbidden(err) || forbidden.Status != JobLogPermissionDenied || forbidden.Available {
		t.Fatalf("forbidden = %+v, err = %v", forbidden, err)
	}
}

func TestJobLogDoesNotFollowRedirectsOrCrossOriginLinks(t *testing.T) {
	t.Parallel()
	t.Run("cross origin link", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"https://evil.example/log"}`))
		}))
		_, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 1024)
		if !errors.Is(err, ErrUnsafeLink) || calls.Load() != 1 {
			t.Fatalf("err = %v, calls = %d, want ErrUnsafeLink and one request", err, calls.Load())
		}
	})

	t.Run("redirect", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			switch r.URL.Path {
			case "/jobExecution/jobs/job-1":
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"/files/files/log-1"}`))
			case "/files/files/log-1/content":
				http.Redirect(w, r, "/login", http.StatusFound)
			default:
				t.Fatalf("unexpected redirect target %s", r.URL.Path)
			}
		}))
		info, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", 1024)
		if err == nil || info.Status != JobLogUnexpectedContent {
			t.Fatalf("info = %+v, err = %v, want redirect rejection", info, err)
		}
		if calls.Load() != 2 {
			t.Fatalf("calls = %d, want only job and log requests (no redirect follow)", calls.Load())
		}
	})
}

func TestGetJobExecutionJobLogInfoOldMethodRejectsHTML(t *testing.T) {
	t.Parallel()
	client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobExecution/jobs/job-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"/files/files/log-1"}`))
		case "/files/files/log-1/content":
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html>login</html>`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
		}
	}))
	if _, err := client.GetJobExecutionJobLogInfo(context.Background(), "job-1"); !errors.Is(err, ErrUnexpectedContent) {
		t.Fatalf("GetJobExecutionJobLogInfo() error = %v, want ErrUnexpectedContent", err)
	}
}

func TestJobLogBoundedMaxInt64WithoutContentLength(t *testing.T) {
	t.Parallel()
	client := newLogContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobExecution/jobs/job-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"/files/files/log-1"}`))
		case "/files/files/log-1/content":
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("NOTE: max int"))
			if flusher, ok := w.(http.Flusher); ok {
				flusher.Flush()
			}
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
		}
	}))
	info, err := client.GetJobExecutionJobLogInfoBounded(context.Background(), "job-1", math.MaxInt64)
	if err != nil {
		t.Fatalf("GetJobExecutionJobLogInfoBounded() error = %v", err)
	}
	if !info.Available || !info.Complete || info.Content != "NOTE: max int" || info.BytesRead != int64(len("NOTE: max int")) || info.ContentLength != -1 {
		t.Fatalf("info = %+v", info)
	}
}
