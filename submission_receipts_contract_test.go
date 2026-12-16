package viya

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
)

func TestSubmitJobExecutionRequestWithReceiptContract(t *testing.T) {
	t.Parallel()
	t.Run("success", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			if got, want := r.Method, http.MethodPost; got != want {
				t.Fatalf("method = %q, want %q", got, want)
			}
			if got, want := r.RequestURI, "/jobExecution/jobRequests/req%201/jobs"; got != want {
				t.Fatalf("request URI = %q, want %q", got, want)
			}
			if r.ContentLength > 0 {
				t.Fatalf("ContentLength = %d, want empty body", r.ContentLength)
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Location", "/jobExecution/jobs/job-9")
			w.Header().Set("X-Request-ID", "req-jes-9")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"job-9","state":"pending"}`))
		}))
		receipt, err := client.SubmitJobExecutionRequestWithReceipt(context.Background(), "req 1")
		if err != nil {
			t.Fatalf("SubmitJobExecutionRequestWithReceipt() error = %v", err)
		}
		if receipt.Outcome != SubmissionSucceeded || receipt.JobID != "job-9" || receipt.Location != "/jobExecution/jobs/job-9" || receipt.RequestID != "req-jes-9" || receipt.StatusCode != http.StatusCreated {
			t.Fatalf("receipt = %+v", receipt)
		}
		if calls.Load() != 1 {
			t.Fatalf("calls = %d, want 1", calls.Load())
		}
	})

	t.Run("classification and attempts", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			name       string
			status     int
			body       string
			want       SubmissionOutcome
			wantErr    bool
			wantStatus int
		}{
			{"accepted missing id is unknown", http.StatusCreated, `{}`, SubmissionUnknown, true, http.StatusCreated},
			{"bad request rejected", http.StatusBadRequest, `{"message":"bad"}`, SubmissionRejected, true, http.StatusBadRequest},
			{"408 timeout unknown", http.StatusRequestTimeout, `{"message":"timeout"}`, SubmissionUnknown, true, http.StatusRequestTimeout},
			{"503 unavailable unknown", http.StatusServiceUnavailable, `{"message":"down"}`, SubmissionUnknown, true, http.StatusServiceUnavailable},
		} {
			tc := tc
			t.Run(tc.name, func(t *testing.T) {
				t.Parallel()
				var calls atomic.Int32
				client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					calls.Add(1)
					w.Header().Set("Content-Type", "application/json")
					w.Header().Set("X-Request-ID", "req-track")
					w.WriteHeader(tc.status)
					_, _ = w.Write([]byte(tc.body))
				}))
				receipt, err := client.SubmitJobExecutionRequestWithReceipt(context.Background(), "req-1")
				if tc.wantErr && err == nil {
					t.Fatal("error = nil, want error")
				}
				if receipt.Outcome != tc.want || receipt.StatusCode != tc.wantStatus || receipt.RequestID != "req-track" {
					t.Fatalf("receipt = %+v, want outcome %s status %d", receipt, tc.want, tc.wantStatus)
				}
				if calls.Load() != 1 {
					t.Fatalf("calls = %d, want 1", calls.Load())
				}
			})
		}
	})

	t.Run("local validation not sent", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusCreated)
		}))
		receipt, err := client.SubmitJobExecutionRequestWithReceipt(context.Background(), " ")
		if err == nil || receipt.Outcome != SubmissionNotSent {
			t.Fatalf("receipt = %+v, err = %v, want not_sent", receipt, err)
		}
		var paramErr *InvalidParameterError
		if !errors.As(err, &paramErr) {
			t.Fatalf("error = %T, want *InvalidParameterError", err)
		}
		if calls.Load() != 0 {
			t.Fatalf("calls = %d, want 0", calls.Load())
		}
	})

	t.Run("retry option does not retry submission", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer server.Close()
		base, _ := url.Parse(server.URL)
		client, err := New(WithBaseURL(base), WithRetry(3))
		if err != nil {
			t.Fatal(err)
		}
		_, _ = client.SubmitJobExecutionRequestWithReceipt(context.Background(), "req-1")
		if calls.Load() != 1 {
			t.Fatalf("calls = %d, want 1", calls.Load())
		}
	})
}

func TestSubmitJobExecutionCodeWithReceiptValidationAnd408(t *testing.T) {
	t.Parallel()
	t.Run("empty code not sent", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusCreated)
		}))
		receipt, err := client.SubmitJobExecutionCodeWithReceipt(context.Background(), SubmitJobExecutionCodeRequest{Code: "  "})
		if err == nil || receipt.Outcome != SubmissionNotSent {
			t.Fatalf("receipt = %+v, err = %v, want not_sent", receipt, err)
		}
		if calls.Load() != 0 {
			t.Fatalf("calls = %d, want 0", calls.Load())
		}
	})

	t.Run("408 unknown", func(t *testing.T) {
		t.Parallel()
		client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", AcceptSASError)
			w.WriteHeader(http.StatusRequestTimeout)
			_, _ = w.Write([]byte(`{"message":"timeout"}`))
		}))
		receipt, err := client.SubmitJobExecutionCodeWithReceipt(context.Background(), SubmitJobExecutionCodeRequest{Code: "proc options; run;"})
		if err == nil || receipt.Outcome != SubmissionUnknown || receipt.StatusCode != http.StatusRequestTimeout {
			t.Fatalf("receipt = %+v, err = %v, want unknown 408", receipt, err)
		}
	})
}

func TestCreateComputeJobWithReceiptContract(t *testing.T) {
	t.Parallel()
	t.Run("success sends body and returns receipt", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls.Add(1)
			if got, want := r.Method, http.MethodPost; got != want {
				t.Fatalf("method = %q, want %q", got, want)
			}
			if got, want := r.RequestURI, "/compute/sessions/session%201/jobs"; got != want {
				t.Fatalf("request URI = %q, want %q", got, want)
			}
			if got, want := r.Header.Get("Accept"), AcceptComputeJob; got != want {
				t.Fatalf("Accept = %q, want %q", got, want)
			}
			var body CreateComputeJobRequest
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode body: %v", err)
			}
			if len(body.Code) != 2 || body.Code[0] != "data _null_;" || body.Code[1] != "run;" {
				t.Fatalf("body = %+v", body)
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Location", "/compute/sessions/session%201/jobs/job-3")
			w.Header().Set("X-Request-ID", "req-compute-3")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":"job-3","sessionId":"session 1","state":"running","version":1}`))
		}))
		req := CreateComputeJobRequest{Code: []string{"data _null_;", "run;"}, Name: "tfl"}
		receipt, err := client.CreateComputeJobWithReceipt(context.Background(), "session 1", req)
		if err != nil {
			t.Fatalf("CreateComputeJobWithReceipt() error = %v", err)
		}
		if receipt.Outcome != SubmissionSucceeded || receipt.JobID != "job-3" || receipt.SessionID != "session 1" || receipt.Location != "/compute/sessions/session%201/jobs/job-3" || receipt.RequestID != "req-compute-3" || receipt.StatusCode != http.StatusCreated {
			t.Fatalf("receipt = %+v", receipt)
		}
		if calls.Load() != 1 {
			t.Fatalf("calls = %d, want 1", calls.Load())
		}
	})

	t.Run("classification", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			status int
			body   string
			want   SubmissionOutcome
		}{
			{http.StatusBadRequest, `{"message":"bad"}`, SubmissionRejected},
			{http.StatusRequestTimeout, `{"message":"timeout"}`, SubmissionUnknown},
			{http.StatusServiceUnavailable, `{"message":"down"}`, SubmissionUnknown},
			{http.StatusCreated, `{}`, SubmissionUnknown},
		} {
			var calls atomic.Int32
			client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}))
			receipt, err := client.CreateComputeJobWithReceipt(context.Background(), "session-1", CreateComputeJobRequest{CodeURI: "/files/files/code"})
			if err == nil || receipt.Outcome != tc.want || receipt.StatusCode != tc.status {
				t.Fatalf("status %d: receipt = %+v, err = %v, want %s", tc.status, receipt, err, tc.want)
			}
			if calls.Load() != 1 {
				t.Fatalf("status %d calls = %d, want 1", tc.status, calls.Load())
			}
		}
	})

	t.Run("local validation not sent", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.WriteHeader(http.StatusCreated)
		}))
		cases := []struct {
			sessionID string
			req       CreateComputeJobRequest
		}{
			{" ", CreateComputeJobRequest{Code: []string{"run;"}}},
			{"session-1", CreateComputeJobRequest{Code: []string{"  "}}},
			{"session-1", CreateComputeJobRequest{}},
		}
		for _, tc := range cases {
			receipt, err := client.CreateComputeJobWithReceipt(context.Background(), tc.sessionID, tc.req)
			if err == nil || receipt.Outcome != SubmissionNotSent {
				t.Fatalf("receipt = %+v, err = %v, want not_sent", receipt, err)
			}
			var paramErr *InvalidParameterError
			if !errors.As(err, &paramErr) {
				t.Fatalf("error = %T, want *InvalidParameterError", err)
			}
		}
		if calls.Load() != 0 {
			t.Fatalf("calls = %d, want 0", calls.Load())
		}
	})

	t.Run("old and new submissions do not retry on 503", func(t *testing.T) {
		t.Parallel()
		for _, call := range []func(*Client) error{
			func(c *Client) error {
				_, err := c.CreateComputeJob(context.Background(), "session-1", CreateComputeJobRequest{Code: []string{"run;"}})
				return err
			},
			func(c *Client) error {
				_, err := c.CreateComputeJobWithReceipt(context.Background(), "session-1", CreateComputeJobRequest{Code: []string{"run;"}})
				return err
			},
		} {
			var calls atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls.Add(1)
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			base, _ := url.Parse(server.URL)
			client, err := New(WithBaseURL(base), WithRetry(3))
			if err != nil {
				t.Fatal(err)
			}
			if err := call(client); err == nil {
				t.Fatal("submission error = nil, want 503 error")
			}
			server.Close()
			if calls.Load() != 1 {
				t.Fatalf("calls = %d, want 1 (no retry)", calls.Load())
			}
		}
	})
}

func TestSubmissionOutcomeAcceptedAlias(t *testing.T) {
	t.Parallel()
	if SubmissionAccepted != SubmissionSucceeded {
		t.Fatal("SubmissionAccepted must alias SubmissionSucceeded")
	}
	var _ SubmissionOutcome = SubmissionUnknown
}

func TestSubmissionReceiptMalformedSuccessAndTimeoutAreUnknown(t *testing.T) {
	t.Parallel()
	t.Run("malformed success preserves tracking metadata", func(t *testing.T) {
		t.Parallel()
		var calls atomic.Int32
		client := newBatchContractClient(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			calls.Add(1)
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Location", "/compute/sessions/session-1/jobs/job-1")
			w.Header().Set("X-Request-ID", "req-malformed")
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"id":`))
		}))
		receipt, err := client.CreateComputeJobWithReceipt(context.Background(), "session-1", CreateComputeJobRequest{Code: []string{"run;"}})
		if err == nil {
			t.Fatal("error = nil, want decode error")
		}
		if receipt.Outcome != SubmissionUnknown || receipt.StatusCode != http.StatusCreated || receipt.RequestID != "req-malformed" || receipt.Location == "" {
			t.Fatalf("receipt = %+v, want unknown with tracking metadata", receipt)
		}
		if calls.Load() != 1 {
			t.Fatalf("calls = %d, want 1", calls.Load())
		}
	})

	t.Run("timeout transport error is unknown", func(t *testing.T) {
		t.Parallel()
		rt := &countingErrorRoundTripper{err: context.DeadlineExceeded}
		base, _ := url.Parse("https://viya.example.com")
		client, err := New(WithBaseURL(base), WithRoundTripper(rt), WithRetry(3))
		if err != nil {
			t.Fatal(err)
		}
		receipt, err := client.CreateComputeJobWithReceipt(context.Background(), "session-1", CreateComputeJobRequest{Code: []string{"run;"}})
		if err == nil || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("error = %v, want context deadline", err)
		}
		if receipt.Outcome != SubmissionUnknown {
			t.Fatalf("receipt = %+v, want unknown", receipt)
		}
		if rt.calls.Load() != 1 {
			t.Fatalf("round trips = %d, want 1", rt.calls.Load())
		}
	})
}
