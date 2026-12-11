package viya

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestCreateComputeJobSendsCode(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodPost; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.RequestURI, "/compute/sessions/session%201/jobs"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}

		var req CreateComputeJobRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if !reflect.DeepEqual(req.Code, []string{"data _null_;", "run;"}) {
			t.Fatalf("Code = %#v, want %#v", req.Code, []string{"data _null_;", "run;"})
		}

		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"0","sessionId":"session 1","state":"running","version":1}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	job, err := client.CreateComputeJob(t.Context(), "session 1", CreateComputeJobRequest{
		Code: []string{"data _null_;", "run;"},
	})
	if err != nil {
		t.Fatalf("CreateComputeJob() error = %v", err)
	}
	if got, want := job.ID, "0"; got != want {
		t.Fatalf("ID = %q, want %q", got, want)
	}
}

func TestGetComputeJobsListDecodesJobs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/compute/sessions/session-1/jobs"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"id":"0","sessionId":"session-1","state":"completed","jobConditionCode":0}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	jobs, err := client.GetComputeJobsList(t.Context(), "session-1")
	if err != nil {
		t.Fatalf("GetComputeJobsList() error = %v", err)
	}
	if got, want := jobs.Count, 1; got != want {
		t.Fatalf("Count = %d, want %d", got, want)
	}
	if got, want := jobs.Items[0].State, "completed"; got != want {
		t.Fatalf("State = %q, want %q", got, want)
	}
}

func TestCancelComputeJobSendsIfMatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodPut; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/compute/sessions/session-1/jobs/0/state"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("value"), "canceled"; got != want {
			t.Fatalf("value query = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("If-Match"), `"job-etag"`; got != want {
			t.Fatalf("If-Match = %q, want %q", got, want)
		}

		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("canceled\n"))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	state, err := client.CancelComputeJob(t.Context(), "session-1", "0", WithIfMatch(`"job-etag"`))
	if err != nil {
		t.Fatalf("CancelComputeJob() error = %v", err)
	}
	if got, want := state, "canceled"; got != want {
		t.Fatalf("state = %q, want %q", got, want)
	}
}

func TestGetComputeJobsLists(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodGet; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.RequestURI, "/compute/sessions/session-1/jobs"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"count":1,"items":[{"id":"job-1","sessionId":"session-1","state":"completed"}]}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	resp, err := client.GetComputeJobsList(t.Context(), "session-1")
	if err != nil {
		t.Fatalf("GetComputeJobsList() error = %v", err)
	}
	if got, want := resp.Count, 1; got != want {
		t.Fatalf("Count = %d, want %d", got, want)
	}
	if len(resp.Items) != 1 {
		t.Fatalf("len(Items) = %d, want 1", len(resp.Items))
	}
}

func TestGetComputeJobStateReturnsStatusError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"message":"missing job"}`, http.StatusNotFound)
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	_, err = client.GetComputeJobState(t.Context(), "session-1", "0")
	if err == nil {
		t.Fatal("GetComputeJobState() error = nil, want error")
	}
	if !IsNotFound(err) {
		t.Fatalf("error = %q, want HTTP 404 API error", err)
	}
}

func TestWaitComputeJobCompletedPollsImmediately(t *testing.T) {
	t.Parallel()

	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"job-1","state":"completed"}`))
	}))
	defer server.Close()

	u, err := url.Parse(server.URL)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	client := NewClient(t.Context(), WithBaseURL(u))

	start := time.Now()
	job, err := client.WaitComputeJobCompleted(t.Context(), "session-1", "job-1", time.Hour)
	if err != nil {
		t.Fatalf("WaitComputeJobCompleted() error = %v", err)
	}
	if job.State != "completed" {
		t.Fatalf("state = %q, want completed", job.State)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("elapsed = %v, want an immediate first poll", elapsed)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("requests = %d, want 1", got)
	}
}

func TestDeleteComputeJob(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodDelete; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/compute/sessions/session-1/jobs/job-1"; got != want {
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

	if err := client.DeleteComputeJob(t.Context(), "session-1", "job-1"); err != nil {
		t.Fatalf("DeleteComputeJob() error = %v", err)
	}
}
