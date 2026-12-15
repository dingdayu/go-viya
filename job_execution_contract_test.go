package viya

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCancelJobExecutionJobUpdatesStateInsteadOfDeleting(t *testing.T) {
	var methods []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method+" "+r.RequestURI)
		if got, want := r.Method, http.MethodPut; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.RequestURI, "/jobExecution/jobs/job%201/state?value=canceled"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	if err := client.CancelJobExecutionJob(t.Context(), "job 1"); err != nil {
		t.Fatalf("CancelJobExecutionJob() error = %v", err)
	}
	if len(methods) != 1 {
		t.Fatalf("requests = %v, want a single state update", methods)
	}
	if strings.Contains(methods[0], http.MethodDelete) {
		t.Fatalf("requests = %v, cancel must not delete the job", methods)
	}
}

func TestGetJobExecutionJobLogInfoPrefersLogLocation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobExecution/jobs/job-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"/files/files/log-1"}`))
		case "/files/files/log-1/content":
			if got, want := r.Method, http.MethodGet; got != want {
				t.Fatalf("method = %q, want %q", got, want)
			}
			if accept := r.Header.Get("Accept"); !strings.Contains(accept, "text/plain") {
				t.Fatalf("Accept = %q, want text/plain", accept)
			}
			w.Header().Set("Content-Type", "text/plain")
			_, _ = w.Write([]byte("job log from logLocation"))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
		}
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	info, err := client.GetJobExecutionJobLogInfo(t.Context(), "job-1")
	if err != nil {
		t.Fatalf("GetJobExecutionJobLogInfo() error = %v", err)
	}
	if !info.Available || info.Content != "job log from logLocation" {
		t.Fatalf("info = %#v, want available logLocation content", info)
	}
	if got, want := info.Location, "/files/files/log-1"; got != want {
		t.Fatalf("Location = %q, want %q", got, want)
	}
}

func TestGetJobExecutionJobLogInfoRejectsCrossOriginLogLocation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","logLocation":"https://evil.example/log"}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	_, err = client.GetJobExecutionJobLogInfo(t.Context(), "job-1")
	if !errors.Is(err, ErrUnsafeLink) {
		t.Fatalf("error = %v, want ErrUnsafeLink", err)
	}
}

func TestGetJobExecutionJobLogInfoClassifiesMissingAndPermission(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/jobExecution/jobs/job-running":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-running","state":"running"}`))
		case "/jobExecution/jobs/job-gone":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-gone","state":"completed","logLocation":"/files/files/gone"}`))
		case "/files/files/gone/content":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"message":"not found"}`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.RequestURI)
		}
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	info, err := client.GetJobExecutionJobLogInfo(t.Context(), "job-running")
	if err != nil {
		t.Fatalf("GetJobExecutionJobLogInfo(running) error = %v", err)
	}
	if info.Available {
		t.Fatalf("info = %#v, want unavailable while running", info)
	}
	if !strings.Contains(strings.ToLower(info.Reason), "not produced") {
		t.Fatalf("Reason = %q, want not produced", info.Reason)
	}

	info, err = client.GetJobExecutionJobLogInfo(t.Context(), "job-gone")
	if err != nil {
		t.Fatalf("GetJobExecutionJobLogInfo(gone) error = %v", err)
	}
	if info.Available || !strings.Contains(strings.ToLower(info.Reason), "no longer available") {
		t.Fatalf("info = %#v, want unavailable reason", info)
	}
}

func TestSubmitJobExecutionCodeWithReceipt(t *testing.T) {
	t.Parallel()
	t.Run("success", func(t *testing.T) {
		t.Parallel()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if got, want := r.Method, http.MethodPost; got != want {
				t.Fatalf("method = %q", got)
			}
			if got, want := r.URL.Path, "/jobExecution/jobs"; got != want {
				t.Fatalf("path = %q", got)
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Location", "/jobExecution/jobs/job-1")
			w.Header().Set("X-Request-ID", "req-jes")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"job-1","state":"pending"}`))
		}))
		defer server.Close()
		base, _ := url.Parse(server.URL)
		client, err := New(WithBaseURL(base))
		if err != nil {
			t.Fatal(err)
		}
		receipt, err := client.SubmitJobExecutionCodeWithReceipt(context.Background(), SubmitJobExecutionCodeRequest{Code: "proc options; run;"})
		if err != nil {
			t.Fatalf("SubmitJobExecutionCodeWithReceipt() error = %v", err)
		}
		if receipt.Outcome != SubmissionSucceeded || receipt.JobID != "job-1" || receipt.Location != "/jobExecution/jobs/job-1" || receipt.RequestID != "req-jes" {
			t.Fatalf("receipt = %+v", receipt)
		}
	})

	t.Run("rejected and unknown", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			status int
			body   string
			want   SubmissionOutcome
		}{
			{http.StatusBadRequest, `{"message":"bad code"}`, SubmissionRejected},
			{http.StatusServiceUnavailable, `{"message":"unavailable"}`, SubmissionUnknown},
		} {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", AcceptSASError)
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			base, _ := url.Parse(server.URL)
			client, err := New(WithBaseURL(base))
			if err != nil {
				t.Fatal(err)
			}
			receipt, err := client.SubmitJobExecutionCodeWithReceipt(context.Background(), SubmitJobExecutionCodeRequest{Code: "x"})
			server.Close()
			if err == nil || receipt.Outcome != tc.want || receipt.StatusCode != tc.status {
				t.Fatalf("status %d: receipt = %+v, err = %v, want outcome %s", tc.status, receipt, err, tc.want)
			}
		}
	})
}
