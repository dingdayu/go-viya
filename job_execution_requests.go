package viya

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// JobExecutionRequest describes a persisted Job Execution request, typically
// deployed from a SAS Studio flow.
type JobExecutionRequest struct {
	ID                string    `json:"id"`
	Name              string    `json:"name,omitempty"`
	Description       string    `json:"description,omitempty"`
	JobDefinitionURI  string    `json:"jobDefinitionUri,omitempty"`
	CreatedBy         string    `json:"createdBy,omitempty"`
	CreationTimeStamp time.Time `json:"creationTimeStamp,omitempty"`
	ModifiedBy        string    `json:"modifiedBy,omitempty"`
	ModifiedTimeStamp time.Time `json:"modifiedTimeStamp,omitempty"`
	Version           int       `json:"version,omitempty"`
	Links             []Link    `json:"links,omitempty"`
}

// JobExecutionRequestsResponse is a collection of persisted job requests.
type JobExecutionRequestsResponse = ListResponse[JobExecutionRequest]

// GetJobExecutionRequest returns one persisted job request.
func (c *Client) GetJobExecutionRequest(ctx context.Context, jobRequestID string) (resp JobExecutionRequest, err error) {
	if err := requireNonEmpty("jobRequestID", jobRequestID); err != nil {
		return resp, err
	}
	_, err = c.do(ctx, "GetJobExecutionRequest", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/jobExecution/jobRequests/%s", jobRequestID),
		accept: AcceptJSONError,
		result: &resp,
	})
	return resp, err
}

// GetJobExecutionRequests returns persisted job requests visible to the caller.
func (c *Client) GetJobExecutionRequests(ctx context.Context, opts ListOptions) (resp JobExecutionRequestsResponse, err error) {
	_, err = c.do(ctx, "GetJobExecutionRequests", apiCall{
		method: http.MethodGet,
		path:   "/jobExecution/jobRequests",
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: &resp,
	})
	return resp, err
}

// SubmitJobExecutionRequest submits the persisted job request identified by
// jobRequestID. The official operation is createJobRequestJob and the body must
// be empty. Use SubmitJobExecutionCode for ad hoc inline code. The submission
// is never retried automatically.
func (c *Client) SubmitJobExecutionRequest(ctx context.Context, jobRequestID string) (resp JobExecutionJob, err error) {
	if err := requireNonEmpty("jobRequestID", jobRequestID); err != nil {
		return resp, err
	}
	_, err = c.do(ctx, "SubmitJobExecutionRequest", apiCall{
		method:  http.MethodPost,
		path:    c.apiPath("/jobExecution/jobRequests/%s/jobs", jobRequestID),
		accept:  AcceptJSONError,
		result:  &resp,
		noRetry: true,
	})
	return resp, err
}

// SubmitJobExecutionRequestWithReceipt submits a persisted job request and
// returns a typed receipt distinguishing local validation failure, explicit 4xx
// rejection (408 is unknown), acceptance, and an unknown result. It never
// retries the POST.
func (c *Client) SubmitJobExecutionRequestWithReceipt(ctx context.Context, jobRequestID string) (receipt JobExecutionSubmitReceipt, err error) {
	if strings.TrimSpace(jobRequestID) == "" {
		receipt.Outcome = SubmissionNotSent
		return receipt, &InvalidParameterError{Parameter: "jobRequestID", Reason: "must not be empty"}
	}
	var job JobExecutionJob
	httpResp, callErr := c.do(ctx, "SubmitJobExecutionRequestWithReceipt", apiCall{
		method:  http.MethodPost,
		path:    c.apiPath("/jobExecution/jobRequests/%s/jobs", jobRequestID),
		accept:  AcceptJSONError,
		result:  &job,
		noRetry: true,
	})
	return c.finishJobExecutionReceipt("SubmitJobExecutionRequestWithReceipt", job, httpResp, callErr)
}

// WaitJobExecutionJob polls a Job Execution job until it reaches a terminal
// state or ctx ends.
func (c *Client) WaitJobExecutionJob(ctx context.Context, jobID string, interval time.Duration) (JobExecutionJob, error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return JobExecutionJob{}, err
	}
	return waitForState(ctx, interval,
		func(ctx context.Context) (JobExecutionJob, error) {
			return c.GetJobExecutionJob(ctx, jobID)
		},
		func(job JobExecutionJob) bool {
			switch strings.ToLower(strings.TrimSpace(job.State)) {
			case "completed", "failed", "error", "canceled", "cancelled", "timedout", "timed_out":
				return true
			default:
				return false
			}
		},
	)
}
