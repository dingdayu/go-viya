package viya

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
)

func newBatchContractClient(t *testing.T, handler http.Handler) *Client {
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

func validBatchJobRequest(version int) SubmitBatchJobRequest {
	return SubmitBatchJobRequest{
		FileSetID:      "fileset-1",
		SASProgramName: "program.sas",
		Version:        version,
		LauncherOptions: LauncherOptions{
			BatchContextID: "context-1",
			JobName:        "job-name",
		},
	}
}

func TestCreateBatchJobV1PreservesLegacyJSONContentType(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if got, want := r.Method, http.MethodPost; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/batch/jobs"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Accept"), AcceptBatchJob; got != want {
			t.Fatalf("Accept = %q, want %q", got, want)
		}
		if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Fatalf("Content-Type = %q, want application/json legacy v1 wire", got)
		}
		var body SubmitBatchJobRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.Version != 1 || body.FileSetID != "fileset-1" || body.SASProgramName != "program.sas" {
			t.Fatalf("body = %+v, want version 1 request", body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"job-1","state":"pending","version":1}`))
	}))

	req := validBatchJobRequest(1)
	job, err := client.CreateBatchJob(context.Background(), req)
	if err != nil {
		t.Fatalf("CreateBatchJob() error = %v", err)
	}
	if job.ID != "job-1" || calls.Load() != 1 {
		t.Fatalf("job = %+v, calls = %d", job, calls.Load())
	}
}

func TestCreateBatchJobLegacyAcceptsV1WithOutputFields(t *testing.T) {
	t.Parallel()
	client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Content-Type"); !strings.HasPrefix(got, "application/json") {
			t.Fatalf("Content-Type = %q, want legacy application/json", got)
		}
		var body SubmitBatchJobRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.Version != 1 || body.LogFile != "program.log" || body.ListFile != "program.lst" || body.OutputDir != "/pod/output" {
			t.Fatalf("body = %+v, want legacy v1 payload with output fields", body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"job-legacy","state":"pending"}`))
	}))

	req := validBatchJobRequest(1)
	req.LogFile = "program.log"
	req.ListFile = "program.lst"
	req.OutputDir = "/pod/output"
	job, err := client.CreateBatchJob(context.Background(), req)
	if err != nil {
		t.Fatalf("CreateBatchJob() error = %v, want legacy compatibility", err)
	}
	if job.ID != "job-legacy" {
		t.Fatalf("job.ID = %q, want job-legacy", job.ID)
	}
}

func TestCreateBatchJobV2UsesVersionedMediaTypeAndFields(t *testing.T) {
	t.Parallel()
	client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Header.Get("Content-Type"), ContentTypeBatchJobRequestV2; got != want {
			t.Fatalf("Content-Type = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Accept"), AcceptBatchJob; got != want {
			t.Fatalf("Accept = %q, want %q", got, want)
		}
		var body SubmitBatchJobRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.Version != 2 || body.OutputDir != "/pod/output" || body.LogFile != "job.log" || body.ListFile != "job.lst" {
			t.Fatalf("body = %+v, want version 2 output fields", body)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"job-2","state":"pending","version":1}`))
	}))

	req := validBatchJobRequest(2)
	req.OutputDir = "/pod/output"
	req.LogFile = "job.log"
	req.ListFile = "job.lst"
	job, err := client.CreateBatchJob(context.Background(), req)
	if err != nil {
		t.Fatalf("CreateBatchJob() error = %v", err)
	}
	if job.ID != "job-2" {
		t.Fatalf("job.ID = %q, want job-2", job.ID)
	}
}

func TestCreateBatchJobVersionedSendsV1AndV2MediaTypes(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		version int
		want    string
	}{
		{1, ContentTypeBatchJobRequestV1},
		{2, ContentTypeBatchJobRequestV2},
	} {
		t.Run(tc.want, func(t *testing.T) {
			t.Parallel()
			client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if got := r.Header.Get("Content-Type"); got != tc.want {
					t.Fatalf("Content-Type = %q, want %q", got, tc.want)
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusCreated)
				_, _ = w.Write([]byte(`{"id":"job-v","state":"pending"}`))
			}))
			job, err := client.CreateBatchJobVersioned(context.Background(), validBatchJobRequest(tc.version))
			if err != nil || job.ID != "job-v" {
				t.Fatalf("CreateBatchJobVersioned() = %+v, %v", job, err)
			}
		})
	}
}

func TestCreateBatchJobRejectsInvalidRequestsBeforeSending(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		mutate func(*SubmitBatchJobRequest)
	}{
		{"version zero", func(r *SubmitBatchJobRequest) { r.Version = 0 }},
		{"version three", func(r *SubmitBatchJobRequest) { r.Version = 3 }},
		{"missing file set", func(r *SubmitBatchJobRequest) { r.FileSetID = " " }},
		{"missing program", func(r *SubmitBatchJobRequest) { r.SASProgramName = "" }},
		{"missing context", func(r *SubmitBatchJobRequest) { r.LauncherOptions.BatchContextID = "" }},
		{"bad restart type", func(r *SubmitBatchJobRequest) { r.RestartType = "checkpoint" }},
		{"v1 log file", func(r *SubmitBatchJobRequest) { r.Version = 1; r.LogFile = "job.log" }},
		{"v1 list file", func(r *SubmitBatchJobRequest) { r.Version = 1; r.ListFile = "job.lst" }},
		{"v1 output dir", func(r *SubmitBatchJobRequest) { r.Version = 1; r.OutputDir = "/pod/out" }},
		{"long log path", func(r *SubmitBatchJobRequest) { r.Version = 2; r.LogFile = strings.Repeat("a", 1001) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(http.StatusCreated)
			}))
			defer server.Close()
			base, _ := url.Parse(server.URL)
			client, err := New(WithBaseURL(base))
			if err != nil {
				t.Fatal(err)
			}
			req := validBatchJobRequest(2)
			tc.mutate(&req)
			if _, err := client.CreateBatchJobVersioned(context.Background(), req); err == nil {
				t.Fatal("CreateBatchJobVersioned() error = nil, want validation error")
			} else {
				var paramErr *InvalidParameterError
				if !errors.As(err, &paramErr) {
					t.Fatalf("error = %T %v, want *InvalidParameterError", err, err)
				}
			}
			if receipt, err := client.CreateBatchJobWithReceipt(context.Background(), req); err == nil {
				t.Fatal("CreateBatchJobWithReceipt() error = nil, want validation error")
			} else if receipt.Outcome != SubmissionNotSent {
				t.Fatalf("receipt.Outcome = %q, want not_sent", receipt.Outcome)
			}
			if calls.Load() != 0 {
				t.Fatalf("requests = %d, want 0 for invalid request", calls.Load())
			}
		})
	}
}

func TestCreateBatchJobWithReceiptSuccessAndValidatedLocation(t *testing.T) {
	t.Parallel()
	client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Header.Get("Content-Type"), ContentTypeBatchJobRequestV2; got != want {
			t.Fatalf("Content-Type = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Location", "/batch/jobs/job-7")
		w.Header().Set("X-Request-ID", "req-7")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"job-7","state":"pending","version":1}`))
	}))

	receipt, err := client.CreateBatchJobWithReceipt(context.Background(), validBatchJobRequest(2))
	if err != nil {
		t.Fatalf("CreateBatchJobWithReceipt() error = %v", err)
	}
	if receipt.Outcome != SubmissionSucceeded || receipt.JobID != "job-7" || receipt.Job.ID != "job-7" {
		t.Fatalf("receipt = %+v, want succeeded job-7", receipt)
	}
	if receipt.Location != "/batch/jobs/job-7" || receipt.RequestID != "req-7" || receipt.StatusCode != http.StatusCreated {
		t.Fatalf("receipt metadata = %+v", receipt)
	}
	if receipt.RequestContentType != ContentTypeBatchJobRequestV2 {
		t.Fatalf("RequestContentType = %q", receipt.RequestContentType)
	}
}

func TestCreateBatchJobWithReceiptDropsUnsafeLocation(t *testing.T) {
	t.Parallel()
	client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Location", "https://evil.example/batch/jobs/job-7")
		w.Header().Set("X-Request-ID", "req-8")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"job-7","state":"pending"}`))
	}))
	receipt, err := client.CreateBatchJobWithReceipt(context.Background(), validBatchJobRequest(1))
	if err != nil {
		t.Fatalf("CreateBatchJobWithReceipt() error = %v", err)
	}
	if receipt.Outcome != SubmissionSucceeded || receipt.Location != "" {
		t.Fatalf("receipt = %+v, want success with unsafe Location dropped", receipt)
	}
}

func TestCreateBatchJobWithReceiptRejectedAndUnknown(t *testing.T) {
	t.Parallel()
	t.Run("rejected 400", func(t *testing.T) {
		t.Parallel()
		client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", AcceptSASError)
			w.Header().Set("X-Request-ID", "req-bad")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"message":"bad request","httpStatusCode":400}`))
		}))
		receipt, err := client.CreateBatchJobWithReceipt(context.Background(), validBatchJobRequest(2))
		if err == nil {
			t.Fatal("error = nil, want API error")
		}
		if receipt.Outcome != SubmissionRejected || receipt.StatusCode != http.StatusBadRequest || receipt.RequestID != "req-bad" {
			t.Fatalf("receipt = %+v, want rejected 400", receipt)
		}
		requireAPIStatus(t, err, http.StatusBadRequest)
	})

	t.Run("missing resource id is unknown", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Request-ID", "req-empty")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{}`))
		}))
		receipt, err := client.CreateBatchJobWithReceipt(context.Background(), validBatchJobRequest(2))
		if err == nil {
			t.Fatal("error = nil, want unknown outcome error")
		}
		if receipt.Outcome != SubmissionUnknown || receipt.RequestID != "req-empty" || receipt.StatusCode != http.StatusCreated {
			t.Fatalf("receipt = %+v, want unknown", receipt)
		}
		if calls.Load() != 1 {
			t.Fatalf("calls = %d, want 1 (no retry)", calls.Load())
		}
	})

	t.Run("408 request timeout is unknown and not retried", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", AcceptSASError)
			w.Header().Set("X-Request-ID", "req-timeout")
			w.WriteHeader(http.StatusRequestTimeout)
			_, _ = w.Write([]byte(`{"message":"timed out"}`))
		}))
		receipt, err := client.CreateBatchJobWithReceipt(context.Background(), validBatchJobRequest(2))
		if err == nil {
			t.Fatal("error = nil, want timeout API error")
		}
		if receipt.Outcome != SubmissionUnknown || receipt.StatusCode != http.StatusRequestTimeout || receipt.RequestID != "req-timeout" {
			t.Fatalf("receipt = %+v, want unknown on 408", receipt)
		}
		if calls.Load() != 1 {
			t.Fatalf("calls = %d, want 1 (no retry)", calls.Load())
		}
	})

	t.Run("transport error is unknown and not retried", func(t *testing.T) {
		t.Parallel()
		rt := &countingErrorRoundTripper{err: errors.New("connection reset")}
		base, _ := url.Parse("https://viya.example.com")
		client, err := New(WithBaseURL(base), WithRoundTripper(rt), WithRetry(3))
		if err != nil {
			t.Fatal(err)
		}
		receipt, err := client.CreateBatchJobWithReceipt(context.Background(), validBatchJobRequest(2))
		if err == nil {
			t.Fatal("error = nil, want transport error")
		}
		if receipt.Outcome != SubmissionUnknown {
			t.Fatalf("receipt.Outcome = %q, want unknown", receipt.Outcome)
		}
		if rt.calls.Load() != 1 {
			t.Fatalf("round trips = %d, want 1 (submission must not retry)", rt.calls.Load())
		}
	})
}

type countingErrorRoundTripper struct {
	err   error
	calls atomic.Int32
}

func (rt *countingErrorRoundTripper) RoundTrip(*http.Request) (*http.Response, error) {
	rt.calls.Add(1)
	return nil, rt.err
}
