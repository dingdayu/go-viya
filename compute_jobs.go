package viya

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// ComputeJob describes a SAS Viya Compute job submitted to a session.
type ComputeJob struct {
	ID                 string                   `json:"id"`
	SessionID          string                   `json:"sessionId"`
	Name               string                   `json:"name"`
	Description        string                   `json:"description"`
	State              string                   `json:"state"`
	JobConditionCode   int                      `json:"jobConditionCode"`
	CreationTimeStamp  time.Time                `json:"creationTimeStamp"`
	CompletedTimeStamp time.Time                `json:"completedTimeStamp"`
	LogStatistics      *ComputeOutputStatistics `json:"logStatistics,omitempty"`
	ListingStatistics  *ComputeOutputStatistics `json:"listingStatistics,omitempty"`
	Version            int                      `json:"version"`
	Links              []Link                   `json:"links"`
	// ETag is the current resource ETag from the response, when provided.
	ETag string `json:"-"`
	// JobConditionKnown reports whether jobConditionCode was present in the
	// response as a JSON number. A missing member and an explicit null both
	// leave it false, so callers never mistake an absent code for SYSCC=0.
	JobConditionKnown bool `json:"-"`
}

// UnmarshalJSON records whether jobConditionCode was actually supplied.
func (j *ComputeJob) UnmarshalJSON(data []byte) error {
	type computeJobAlias ComputeJob
	var alias computeJobAlias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}
	*j = ComputeJob(alias)
	var probe struct {
		JobConditionCode json.RawMessage `json:"jobConditionCode"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return err
	}
	raw := bytes.TrimSpace(probe.JobConditionCode)
	j.JobConditionKnown = len(raw) > 0 && !bytes.Equal(raw, []byte("null"))
	return nil
}

// ComputeJobsResponse is a collection of SAS Viya Compute jobs.
type ComputeJobsResponse = ListResponse[ComputeJob]

// CreateComputeJobRequest is the request body for submitting SAS code to a Compute session.
type CreateComputeJobRequest struct {
	Version     int                       `json:"version,omitempty"`
	Name        string                    `json:"name,omitempty"`
	Description string                    `json:"description,omitempty"`
	Environment *ComputeEnvironment       `json:"environment,omitempty"`
	Variables   map[string]any            `json:"variables,omitempty"`
	Code        []string                  `json:"code,omitempty"`
	CodeURI     string                    `json:"codeUri,omitempty"`
	Resources   []ComputeExternalResource `json:"resources,omitempty"`
	Attributes  map[string]any            `json:"attributes,omitempty"`
}

// CreateComputeJob executes SAS code asynchronously in a SAS Viya Compute session.
func (c *Client) CreateComputeJob(ctx context.Context, sessionId string, req CreateComputeJobRequest) (resp ComputeJob, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "CreateComputeJob", apiCall{
		method:  http.MethodPost,
		path:    c.apiPath("/compute/sessions/%s/jobs", sessionId),
		accept:  AcceptComputeJob,
		body:    req,
		result:  &resp,
		noRetry: true,
	})
	return resp, err
}

// ComputeJobReceipt records the verifiable result of one Compute job creation
// call. Submission is not retried and is not guaranteed to be idempotent.
type ComputeJobReceipt struct {
	Outcome    SubmissionOutcome
	JobID      string
	Location   string
	RequestID  string
	StatusCode int
	SessionID  string
	Job        ComputeJob
}

// CreateComputeJobWithReceipt creates a Compute job and returns a typed receipt
// distinguishing local validation failure, explicit 4xx rejection (408 is
// unknown), acceptance, and an unknown result. It never retries the POST.
func (c *Client) CreateComputeJobWithReceipt(ctx context.Context, sessionId string, req CreateComputeJobRequest) (receipt ComputeJobReceipt, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		receipt.Outcome = SubmissionNotSent
		return receipt, err
	}
	if !computeJobRequestHasCode(req) {
		receipt.Outcome = SubmissionNotSent
		return receipt, &InvalidParameterError{Parameter: "code", Reason: "must specify code or codeUri"}
	}
	receipt.SessionID = sessionId
	var job ComputeJob
	httpResp, callErr := c.do(ctx, "CreateComputeJobWithReceipt", apiCall{
		method:  http.MethodPost,
		path:    c.apiPath("/compute/sessions/%s/jobs", sessionId),
		accept:  AcceptComputeJob,
		body:    req,
		result:  &job,
		noRetry: true,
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
		return receipt, fmt.Errorf("viya: CreateComputeJobWithReceipt: HTTP %d response did not include the created job ID", receipt.StatusCode)
	}
	receipt.Outcome = SubmissionSucceeded
	return receipt, nil
}

func computeJobRequestHasCode(req CreateComputeJobRequest) bool {
	if strings.TrimSpace(req.CodeURI) != "" {
		return true
	}
	for _, line := range req.Code {
		if strings.TrimSpace(line) != "" {
			return true
		}
	}
	return false
}

// GetComputeJobsList returns current jobs for a SAS Viya Compute session.
func (c *Client) GetComputeJobsList(ctx context.Context, sessionId string) (resp ComputeJobsResponse, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetComputeJobsList", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/sessions/%s/jobs", sessionId),
		accept: AcceptCollection,
		result: &resp,
	})
	return resp, err
}

// GetComputeJobInfo returns information about a SAS Viya Compute job.
func (c *Client) GetComputeJobInfo(ctx context.Context, sessionId string, jobId string) (resp ComputeJob, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("jobId", jobId); err != nil {
		return resp, err
	}

	httpResp, err := c.do(ctx, "GetComputeJobInfo", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/sessions/%s/jobs/%s", sessionId, jobId),
		accept: AcceptComputeJob,
		result: &resp,
	})
	if err != nil {
		return resp, err
	}
	resp.ETag = httpResp.Header().Get("ETag")
	return resp, nil
}

// DeleteComputeJob deletes a SAS Viya Compute job and its session access points.
func (c *Client) DeleteComputeJob(ctx context.Context, sessionId string, jobId string) (err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return err
	}
	if err := requireNonEmpty("jobId", jobId); err != nil {
		return err
	}

	_, err = c.do(ctx, "DeleteComputeJob", apiCall{
		method: http.MethodDelete,
		path:   c.apiPath("/compute/sessions/%s/jobs/%s", sessionId, jobId),
		accept: AcceptErrorOnly,
	})
	return err
}

// GetComputeJobState returns the plain-text state for a SAS Viya Compute job.
func (c *Client) GetComputeJobState(ctx context.Context, sessionId string, jobId string) (state string, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return "", err
	}
	if err := requireNonEmpty("jobId", jobId); err != nil {
		return "", err
	}

	resp, err := c.do(ctx, "GetComputeJobState", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/sessions/%s/jobs/%s/state", sessionId, jobId),
		accept: AcceptTextError,
	})
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(resp.String()), nil
}

// SetComputeJobState updates the state of a SAS Viya Compute job.
//
// SAS Viya requires the current ETag in ifMatch for this operation.
func (c *Client) SetComputeJobState(ctx context.Context, sessionId string, jobId string, state string, opts ...RequestOption) (newState string, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return "", err
	}
	if err := requireNonEmpty("jobId", jobId); err != nil {
		return "", err
	}

	resp, err := c.do(ctx, "SetComputeJobState", apiCall{
		method:  http.MethodPut,
		path:    c.apiPath("/compute/sessions/%s/jobs/%s/state", sessionId, jobId),
		accept:  AcceptTextError,
		ifMatch: applyRequestOptions(opts).ifMatch,
		query:   map[string]string{"value": state},
	})
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(resp.String()), nil
}

// WaitComputeJobCompleted polls a SAS Viya Compute job until it reaches a
// terminal state. It performs the first poll immediately and returns the most
// recent job details when the context ends or polling fails.
func (c *Client) WaitComputeJobCompleted(ctx context.Context, sessionId string, jobId string, interval time.Duration) (jobInfo ComputeJob, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return jobInfo, err
	}
	if err := requireNonEmpty("jobId", jobId); err != nil {
		return jobInfo, err
	}

	ctx, span := c.tracer.Start(ctx, "WaitComputeJobCompleted")
	defer span.End()

	return waitForState(ctx, interval,
		func(ctx context.Context) (ComputeJob, error) {
			return c.GetComputeJobInfo(ctx, sessionId, jobId)
		},
		func(job ComputeJob) bool {
			switch strings.ToLower(strings.TrimSpace(job.State)) {
			case "completed", "failed", "canceled", "cancelled", "error", "timedout", "timed_out", "warning":
				return true
			default:
				return false
			}
		},
	)
}

// CancelComputeJob requests cancellation of a SAS Viya Compute job.
func (c *Client) CancelComputeJob(ctx context.Context, sessionId string, jobId string, opts ...RequestOption) (state string, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return "", err
	}
	if err := requireNonEmpty("jobId", jobId); err != nil {
		return "", err
	}

	return c.SetComputeJobState(ctx, sessionId, jobId, "canceled", opts...)
}
