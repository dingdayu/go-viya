package viya

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dingdayu/go-viya/internal/rest"
)

// BatchJob describes a SAS Viya Batch job and its execution state.
type BatchJob struct {
	ID string `json:"id"`

	Name               string    `json:"name"`
	State              string    `json:"state"`
	CreatedBy          string    `json:"createdBy"`
	CreationTimeStamp  time.Time `json:"creationTimeStamp"`
	StartedTimeStamp   time.Time `json:"startedTimeStamp"`
	SubmittedTimeStamp time.Time `json:"submittedTimeStamp"`
	EndedTimeStamp     time.Time `json:"endedTimeStamp"`
	ModifiedBy         string    `json:"modifiedBy"`
	ModifiedTimeStamp  time.Time `json:"modifiedTimeStamp"`

	ContextID     string `json:"contextId"`
	FileSetID     string `json:"fileSetId"`
	ExecutionHost string `json:"executionHost"`
	LogFile       string `json:"logFile"`
	ProcessID     string `json:"processId"`
	WorkloadJobID string `json:"workloadJobId"`
	ReturnCode    int    `json:"returnCode"`
	Version       int    `json:"version"`
	Links         []Link `json:"links"`
	// ReturnCodeKnown reports whether returnCode was present in the response
	// as a JSON number. A missing member and an explicit null both leave it
	// false, so a completed job with no reported return code is not treated as
	// return code 0.
	ReturnCodeKnown bool `json:"-"`
}

// UnmarshalJSON records whether returnCode was actually supplied.
func (j *BatchJob) UnmarshalJSON(data []byte) error {
	type batchJobAlias BatchJob
	var alias batchJobAlias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}
	*j = BatchJob(alias)
	var probe struct {
		ReturnCode json.RawMessage `json:"returnCode"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return err
	}
	raw := bytes.TrimSpace(probe.ReturnCode)
	j.ReturnCodeKnown = len(raw) > 0 && !bytes.Equal(raw, []byte("null"))
	return nil
}

// BatchJobsResponse is a collection of SAS Viya Batch jobs.
type BatchJobsResponse = ListResponse[BatchJob]

// GetBatchJobsList returns SAS Viya Batch jobs visible to the caller.
func (c *Client) GetBatchJobsList(ctx context.Context, opts ...ListOptions) (resp BatchJobsResponse, err error) {
	_, err = c.do(ctx, "GetBatchJobsList", apiCall{
		method: http.MethodGet,
		path:   "/batch/jobs",
		accept: AcceptCollection,
		query:  listQuery(firstListOptions(opts)),
		result: &resp,
	})
	return resp, err
}

// GetBatchJobInfo returns details for a SAS Viya Batch job.
func (c *Client) GetBatchJobInfo(ctx context.Context, jobID string) (resp BatchJob, err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetBatchJobInfo", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/batch/jobs/%s", jobID),
		accept: AcceptBatchJobState,
		result: &resp,
	})
	return resp, err
}

// Batch job request schema versions supported by the Batch API.
const (
	BatchJobRequestVersion1 = 1
	BatchJobRequestVersion2 = 2
)

// SubmitBatchJobRequest is the request body for creating a SAS Viya Batch job.
//
// FileSetID, SASProgramName, and LauncherOptions.BatchContextID are required
// for both versions. The SAS program is transported in the file set; an
// absolute SASProgramName is not treated as a NAS or pod path.
//
// LogFile, ListFile, and OutputDir are available only in version 2. They name
// paths inside the Batch server pod (or, for a file name without a directory,
// files placed under OutputDir/the file set) and require the deployment to grant
// the job access to that pod filesystem. They do not enable starting a program
// directly from a NAS mount.
//
// CreateBatchJob is the legacy compatibility entry point: it preserves the
// established application/json wire for version 1 requests, including callers
// that historically supplied LogFile/ListFile/OutputDir with Version 1. Version
// 2 requests use the versioned v2 media type. Use CreateBatchJobVersioned or
// CreateBatchJobWithReceipt for the strict v1/v2 validation path.
type SubmitBatchJobRequest struct {
	FileSetID       string          `json:"fileSetId"`
	LauncherOptions LauncherOptions `json:"launcherOptions"`
	RestartType     string          `json:"restartType"`
	SASProgramName  string          `json:"sasProgramName"`
	SASOptions      string          `json:"sasOptions"`
	WatchOutput     bool            `json:"watchOutput"`
	OutputDir       string          `json:"outputDir"`
	LogFile         string          `json:"logFile"`
	ListFile        string          `json:"listFile"`
	Version         int             `json:"version"`
}

// Validate checks the request against the documented Batch SAS job request
// schema before any network request is made.
func (r SubmitBatchJobRequest) Validate() error {
	switch r.Version {
	case BatchJobRequestVersion1, BatchJobRequestVersion2:
	case 0:
		return &InvalidParameterError{Parameter: "version", Reason: "must be 1 or 2"}
	default:
		return &InvalidParameterError{Parameter: "version", Reason: "must be 1 or 2"}
	}
	if strings.TrimSpace(r.FileSetID) == "" {
		return &InvalidParameterError{Parameter: "fileSetId", Reason: "must not be empty"}
	}
	if strings.TrimSpace(r.LauncherOptions.BatchContextID) == "" {
		return &InvalidParameterError{Parameter: "launcherOptions.batchContextId", Reason: "must not be empty"}
	}
	if strings.TrimSpace(r.SASProgramName) == "" {
		return &InvalidParameterError{Parameter: "sasProgramName", Reason: "must not be empty"}
	}
	if r.RestartType != "" {
		switch r.RestartType {
		case "job", "label", "none", "step":
		default:
			return &InvalidParameterError{Parameter: "restartType", Reason: "must be job, label, none, or step"}
		}
	}
	if r.Version == BatchJobRequestVersion1 {
		for _, field := range []struct {
			name  string
			value string
		}{
			{"logFile", r.LogFile},
			{"listFile", r.ListFile},
			{"outputDir", r.OutputDir},
		} {
			if strings.TrimSpace(field.value) != "" {
				return &InvalidParameterError{Parameter: field.name, Reason: "requires batch job request version 2"}
			}
		}
	}
	for _, field := range []struct {
		name  string
		value string
		max   int
	}{
		{"sasOptions", r.SASOptions, 1000},
		{"logFile", r.LogFile, 1000},
		{"listFile", r.ListFile, 1000},
		{"outputDir", r.OutputDir, 1000},
		{"launcherOptions.jobName", r.LauncherOptions.JobName, 100},
		{"launcherOptions.requiredResources", r.LauncherOptions.RequiredResources, 500},
		{"launcherOptions.workloadQueueName", r.LauncherOptions.WorkloadQueueName, 250},
	} {
		if utf8.RuneCountInString(field.value) > field.max {
			return &InvalidParameterError{Parameter: field.name, Reason: fmt.Sprintf("must not exceed %d characters", field.max)}
		}
	}
	return nil
}

func (r SubmitBatchJobRequest) strictRequestContentType() (string, error) {
	if err := r.Validate(); err != nil {
		return "", err
	}
	if r.Version == BatchJobRequestVersion2 {
		return ContentTypeBatchJobRequestV2, nil
	}
	return ContentTypeBatchJobRequestV1, nil
}

func (r SubmitBatchJobRequest) legacyRequestContentType() string {
	if r.Version == BatchJobRequestVersion2 {
		return ContentTypeBatchJobRequestV2
	}
	// Preserve the established v1 application/json wire path for existing callers.
	return ""
}

// LauncherOptions configures how SAS Viya Batch launches a job.
type LauncherOptions struct {
	BatchContextID    string `json:"batchContextId"`
	JobName           string `json:"jobName"`
	RequiredResources string `json:"requiredResources"`
	WorkloadQueueName string `json:"workloadQueueName"`
}

// SubmissionOutcome reports whether a create/submit request was accepted,
// explicitly rejected, or could not be confirmed.
type SubmissionOutcome string

const (
	// SubmissionSucceeded means the server accepted the request and returned a
	// created resource with an ID.
	SubmissionSucceeded SubmissionOutcome = "succeeded"
	// SubmissionAccepted is an alias for SubmissionSucceeded.
	SubmissionAccepted = SubmissionSucceeded
	// SubmissionRejected means the server explicitly rejected the request (4xx).
	SubmissionRejected SubmissionOutcome = "rejected"
	// SubmissionUnknown means the request may or may not have been applied. Callers
	// must not assume the operation did not happen and must not blindly retry it.
	SubmissionUnknown SubmissionOutcome = "unknown"
	// SubmissionNotSent means local validation failed before any request was sent.
	SubmissionNotSent SubmissionOutcome = "not_sent"
)

// BatchJobReceipt records the verifiable result of one Batch job creation call.
// A missing or ambiguous response yields SubmissionUnknown rather than implying
// that the job was not created; submission is not guaranteed to be idempotent.
type BatchJobReceipt struct {
	Outcome            SubmissionOutcome
	JobID              string
	Location           string
	RequestID          string
	StatusCode         int
	RequestContentType string
	Job                BatchJob
}

// CreateBatchJob submits a SAS Viya Batch job.
//
// req.FileSetID should identify a file set that contains the SAS program named
// by req.SASProgramName and any related input files.
//
// CreateBatchJob is the legacy compatibility entry point. Version 1 keeps the
// existing application/json request media type and does not apply the newer
// strict v1/v2 field-combination validation, so older callers that sent
// Version 1 together with LogFile/ListFile/OutputDir continue to work. Version
// 2 uses ContentTypeBatchJobRequestV2. Use CreateBatchJobVersioned or
// CreateBatchJobWithReceipt for the strict versioned submission path. A
// submission is never retried automatically.
func (c *Client) CreateBatchJob(ctx context.Context, req SubmitBatchJobRequest) (resp BatchJob, err error) {
	resp, _, err = c.createBatchJobLegacy(ctx, "CreateBatchJob", req)
	return resp, err
}

// CreateBatchJobVersioned submits a SAS Viya Batch job through the strict
// versioned path with ContentTypeBatchJobRequestV1 or
// ContentTypeBatchJobRequestV2. It rejects invalid field/version combinations
// before sending a request.
func (c *Client) CreateBatchJobVersioned(ctx context.Context, req SubmitBatchJobRequest) (resp BatchJob, err error) {
	resp, _, err = c.createBatchJobStrict(ctx, "CreateBatchJobVersioned", req)
	return resp, err
}

func (c *Client) createBatchJobLegacy(ctx context.Context, operation string, req SubmitBatchJobRequest) (BatchJob, *rest.Response, error) {
	var resp BatchJob
	httpResp, err := c.do(ctx, operation, apiCall{
		method:      http.MethodPost,
		path:        "/batch/jobs",
		accept:      AcceptBatchJob,
		body:        req,
		contentType: req.legacyRequestContentType(),
		result:      &resp,
		noRetry:     true,
	})
	if err != nil {
		return resp, httpResp, err
	}
	return resp, httpResp, nil
}

func (c *Client) createBatchJobStrict(ctx context.Context, operation string, req SubmitBatchJobRequest) (BatchJob, *rest.Response, error) {
	var resp BatchJob
	contentType, err := req.strictRequestContentType()
	if err != nil {
		return resp, nil, fmt.Errorf("viya: %s: %w", operation, err)
	}
	httpResp, err := c.do(ctx, operation, apiCall{
		method:      http.MethodPost,
		path:        "/batch/jobs",
		accept:      AcceptBatchJob,
		body:        req,
		contentType: contentType,
		result:      &resp,
		noRetry:     true,
	})
	if err != nil {
		return resp, httpResp, err
	}
	return resp, httpResp, nil
}

// CreateBatchJobWithReceipt submits a SAS Viya Batch job using an explicit
// versioned request media type and returns a typed receipt that distinguishes
// success, explicit rejection, and an unknown result. It never retries the POST.
func (c *Client) CreateBatchJobWithReceipt(ctx context.Context, req SubmitBatchJobRequest) (receipt BatchJobReceipt, err error) {
	receipt.Outcome = SubmissionNotSent
	contentType, validationErr := req.strictRequestContentType()
	if validationErr != nil {
		return receipt, fmt.Errorf("viya: CreateBatchJobWithReceipt: %w", validationErr)
	}
	receipt.RequestContentType = contentType

	var job BatchJob
	httpResp, callErr := c.do(ctx, "CreateBatchJobWithReceipt", apiCall{
		method:      http.MethodPost,
		path:        "/batch/jobs",
		accept:      AcceptBatchJob,
		body:        req,
		contentType: contentType,
		result:      &job,
		noRetry:     true,
	})
	if callErr != nil {
		receipt.Outcome = classifySubmissionError(callErr)
		if apiErr, ok := AsAPIError(callErr); ok {
			receipt.StatusCode = apiErr.StatusCode
			receipt.RequestID = apiErr.RequestID
		} else if httpResp != nil {
			receipt.StatusCode = httpResp.StatusCode()
			receipt.RequestID = responseRequestID(httpResp.Header())
			receipt.Location = validatedReceiptLocation(c, httpResp.Header().Get("Location"))
		}
		return receipt, callErr
	}
	if httpResp != nil {
		receipt.StatusCode = httpResp.StatusCode()
		receipt.RequestID = responseRequestID(httpResp.Header())
		receipt.Location = validatedReceiptLocation(c, httpResp.Header().Get("Location"))
	}
	receipt.Job = job
	receipt.JobID = job.ID
	if strings.TrimSpace(job.ID) == "" {
		receipt.Outcome = SubmissionUnknown
		return receipt, fmt.Errorf("viya: CreateBatchJobWithReceipt: HTTP %d response did not include the created job ID", receipt.StatusCode)
	}
	receipt.Outcome = SubmissionSucceeded
	return receipt, nil
}

func classifySubmissionError(err error) SubmissionOutcome {
	if apiErr, ok := AsAPIError(err); ok {
		if apiErr.StatusCode == http.StatusRequestTimeout {
			return SubmissionUnknown
		}
		if apiErr.StatusCode >= http.StatusBadRequest && apiErr.StatusCode < http.StatusInternalServerError {
			return SubmissionRejected
		}
		return SubmissionUnknown
	}
	// Transport errors, timeouts, lost responses, and malformed successful
	// responses may have reached the server and cannot be confirmed.
	return SubmissionUnknown
}

func validatedReceiptLocation(c *Client, location string) string {
	location = strings.TrimSpace(location)
	if location == "" {
		return ""
	}
	if _, err := c.Resolve(location); err != nil {
		return ""
	}
	return location
}

// DeleteBatchJob deletes a SAS Viya Batch job.
func (c *Client) DeleteBatchJob(ctx context.Context, jobID string) (err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return err
	}

	_, err = c.do(ctx, "DeleteBatchJob", apiCall{
		method: http.MethodDelete,
		path:   c.apiPath("/batch/jobs/%s", jobID),
		accept: AcceptErrorOnly,
	})
	return err
}

// BatchJobInputRequest is the request body for sending STDIN to a running Batch job.
type BatchJobInputRequest struct {
	Input   []string `json:"input"`
	Version int      `json:"version"`
}

// SendBatchJobInput sends STDIN text lines to a running SAS Viya Batch job.
func (c *Client) SendBatchJobInput(ctx context.Context, jobID string, input []string) (err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return err
	}

	_, err = c.do(ctx, "SendBatchJobInput", apiCall{
		method: http.MethodPost,
		path:   c.apiPath("/batch/jobs/%s/input", jobID),
		accept: AcceptErrorOnly,
		body: BatchJobInputRequest{
			Input:   input,
			Version: 1,
		},
	})
	return err
}

// BatchJobOutput describes STDOUT and STDERR text retrieved from a running Batch job.
type BatchJobOutput struct {
	Errors  []string `json:"errors"`
	Output  []string `json:"output"`
	Version int      `json:"version"`
}

// GetBatchJobOutput retrieves STDOUT and STDERR text from a running SAS Viya Batch job.
func (c *Client) GetBatchJobOutput(ctx context.Context, jobID string) (resp BatchJobOutput, err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetBatchJobOutput", apiCall{
		method: http.MethodPost,
		path:   c.apiPath("/batch/jobs/%s/output", jobID),
		accept: AcceptJSONError,
		result: &resp,
	})
	return resp, err
}

// GetBatchJobState returns the plain-text state for a SAS Viya Batch job.
func (c *Client) GetBatchJobState(ctx context.Context, jobID string) (state string, err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return "", err
	}

	resp, err := c.do(ctx, "GetBatchJobState", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/batch/jobs/%s/state", jobID),
		accept: AcceptTextError,
	})
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(resp.String()), nil
}

// CancelBatchJob requests cancellation of a SAS Viya Batch job.
func (c *Client) CancelBatchJob(ctx context.Context, jobID string) (err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return err
	}

	_, err = c.do(ctx, "CancelBatchJob", apiCall{
		method: http.MethodPut,
		path:   c.apiPath("/batch/jobs/%s/state", jobID),
		accept: AcceptErrorOnly,
		query:  map[string]string{"value": "canceled"},
	})
	return err
}

// WaitBatchJobCompleted polls a SAS Viya Batch job until it reaches a terminal
// state.
//
// Terminal states include completed, failed, error, canceled, and timed-out
// variants. It returns the final job details when the job reaches one of them.
// The wait stops early when ctx is canceled or GetBatchJobInfo returns an error.
// In that case, the returned BatchJob contains the most recent job details, if any.
//
// The interval parameter controls the polling frequency. Recommended values:
//   - 500ms for interactive use
//   - 2s for batch processing
//   - 5s for background monitoring
func (c *Client) WaitBatchJobCompleted(ctx context.Context, jobID string, interval time.Duration) (jobInfo BatchJob, err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return jobInfo, err
	}

	ctx, span := c.tracer.Start(ctx, "WaitBatchJobCompleted")
	defer span.End()

	return waitForState(ctx, interval,
		func(ctx context.Context) (BatchJob, error) {
			return c.GetBatchJobInfo(ctx, jobID)
		},
		func(job BatchJob) bool {
			switch strings.ToLower(strings.TrimSpace(job.State)) {
			case "completed", "failed", "error", "canceled", "cancelled", "timedout", "timed_out":
				return true
			default:
				return false
			}
		},
	)
}
