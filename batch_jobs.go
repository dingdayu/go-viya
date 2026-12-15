package viya

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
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

// SubmitBatchJobRequest is the request body for creating a SAS Viya Batch job.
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

// LauncherOptions configures how SAS Viya Batch launches a job.
type LauncherOptions struct {
	BatchContextID    string `json:"batchContextId"`
	JobName           string `json:"jobName"`
	RequiredResources string `json:"requiredResources"`
	WorkloadQueueName string `json:"workloadQueueName"`
}

// CreateBatchJob submits a SAS Viya Batch job.
//
// req.FileSetID should identify a file set that contains the SAS program named
// by req.SASProgramName and any related input files.
func (c *Client) CreateBatchJob(ctx context.Context, req SubmitBatchJobRequest) (resp BatchJob, err error) {
	_, err = c.do(ctx, "CreateBatchJob", apiCall{
		method: http.MethodPost,
		path:   "/batch/jobs",
		accept: AcceptBatchJob,
		body:   req,
		result: &resp,
	})
	return resp, err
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
