package viya

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestSubmitJobExecutionRequestUsesRequestJobPath(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodPost; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.RequestURI, "/jobExecution/jobRequests/req%201/jobs"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}
		if r.ContentLength > 0 {
			t.Fatalf("content length = %d, want empty body", r.ContentLength)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"job-9","state":"pending","jobRequest":{"id":"req 1","version":2}}`))
	}))
	defer server.Close()

	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	job, err := client.SubmitJobExecutionRequest(t.Context(), "req 1")
	if err != nil {
		t.Fatalf("SubmitJobExecutionRequest() error = %v", err)
	}
	if job.ID != "job-9" || job.JobRequest == nil || job.JobRequest.Version != 2 {
		t.Fatalf("job = %#v, want request metadata", job)
	}
}

func TestGetJobExecutionRequestRecordsVersionAndModifiedTime(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.RequestURI, "/jobExecution/jobRequests/req-1"; got != want {
			t.Fatalf("request URI = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"req-1","name":"flow run","version":4,"modifiedTimeStamp":"2026-01-02T03:04:05Z"}`))
	}))
	defer server.Close()

	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	request, err := client.GetJobExecutionRequest(t.Context(), "req-1")
	if err != nil {
		t.Fatalf("GetJobExecutionRequest() error = %v", err)
	}
	if request.Name != "flow run" || request.Version != 4 || request.ModifiedTimeStamp.IsZero() {
		t.Fatalf("request = %#v, want name/version/modified time", request)
	}
}

func TestGetGeneratedCodeSendsReferenceOptionsAndDoesNotExecute(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodPost; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/studioDevelopment/code"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("contextId"), "ctx-1"; got != want {
			t.Fatalf("contextId = %q, want %q", got, want)
		}
		var body StudioCodeGenerationRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.Reference == nil || body.Reference.Path != "/Users/me/flow.flw" {
			t.Fatalf("body = %#v, want content reference", body)
		}
		if body.InitCode == nil || !*body.InitCode {
			t.Fatalf("initCode not forwarded")
		}
		if got, want := r.Header.Get("Content-Type"), ContentTypeStudioCodeRequest; got != want {
			t.Fatalf("Content-Type = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"code":"data _null_; run;"}`))
	}))
	defer server.Close()

	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	initCode := true
	result, err := client.GetGeneratedCode(t.Context(), StudioCodeGenerationRequest{
		Reference: &StudioCodeReference{Type: "content", Path: "/Users/me/flow.flw", MediaType: "application/vnd.sas.dataflow"},
		InitCode:  &initCode,
		ContextID: "ctx-1",
	})
	if err != nil {
		t.Fatalf("GetGeneratedCode() error = %v", err)
	}
	if result.Code != "data _null_; run;" {
		t.Fatalf("code = %q", result.Code)
	}
}
