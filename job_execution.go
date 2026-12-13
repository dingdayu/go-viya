package viya

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// ErrJobLogUnavailable reports that a Job Execution job has no readable log
// yet. It is informational; callers can inspect JobExecutionLogInfo for the
// reason and the job state.
var ErrJobLogUnavailable = errors.New("viya: job log unavailable")

// JobExecutionError describes an error returned on a SAS Viya Job Execution job.
type JobExecutionError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// JobExecutionJobRequest identifies the persisted job request that produced a
// job, when the job was submitted from a job request.
type JobExecutionJobRequest struct {
	ID                string    `json:"id,omitempty"`
	Name              string    `json:"name,omitempty"`
	CreatedBy         string    `json:"createdBy,omitempty"`
	CreationTimeStamp time.Time `json:"creationTimeStamp,omitempty"`
	ModifiedBy        string    `json:"modifiedBy,omitempty"`
	ModifiedTimeStamp time.Time `json:"modifiedTimeStamp,omitempty"`
	Version           int       `json:"version,omitempty"`
}

// JobExecutionJob describes a SAS Viya Job Execution service job.
type JobExecutionJob struct {
	ID                     string                  `json:"id"`
	Name                   string                  `json:"name,omitempty"`
	State                  string                  `json:"state,omitempty"`
	StateDetails           string                  `json:"stateDetails,omitempty"`
	CreatedBy              string                  `json:"createdBy,omitempty"`
	CreationTimeStamp      time.Time               `json:"creationTimeStamp,omitempty"`
	ModifiedBy             string                  `json:"modifiedBy,omitempty"`
	ModifiedTimeStamp      time.Time               `json:"modifiedTimeStamp,omitempty"`
	Results                map[string]string       `json:"results,omitempty"`
	Error                  *JobExecutionError      `json:"error,omitempty"`
	JobRequest             *JobExecutionJobRequest `json:"jobRequest,omitempty"`
	SubmittedByApplication string                  `json:"submittedByApplication,omitempty"`
	LogLocation            string                  `json:"logLocation,omitempty"`
	Links                  []Link                  `json:"links,omitempty"`
	Version                int                     `json:"version,omitempty"`
}

// JobExecutionLogInfo describes whether a Job Execution log is readable.
//
// Available is false when the provider has not produced a log yet or the log
// is no longer retrievable. Permission failures and unsafe links are returned
// as errors instead so callers do not mistake them for an empty log.
type JobExecutionLogInfo struct {
	JobID     string `json:"jobId,omitempty"`
	State     string `json:"state,omitempty"`
	Location  string `json:"location,omitempty"`
	Available bool   `json:"available"`
	Content   string `json:"content,omitempty"`
	Reason    string `json:"reason,omitempty"`
}

// JobExecutionJobsResponse is a collection of SAS Viya Job Execution jobs.
type JobExecutionJobsResponse = ListResponse[JobExecutionJob]

// SubmitJobExecutionCodeRequest is the request for submitting SAS code through Job Execution.
type SubmitJobExecutionCodeRequest struct {
	Name        string
	Code        string
	ContextName string
}

type jobExecutionSubmitBody struct {
	Name          string                 `json:"name,omitempty"`
	JobDefinition jobExecutionDefinition `json:"jobDefinition"`
	Arguments     map[string]string      `json:"arguments,omitempty"`
}

type jobExecutionDefinition struct {
	Type string `json:"type"`
	Code string `json:"code"`
}

// SubmitJobExecutionCode submits SAS code as an asynchronous Job Execution job.
func (c *Client) SubmitJobExecutionCode(ctx context.Context, req SubmitJobExecutionCodeRequest) (resp JobExecutionJob, err error) {
	body := jobExecutionSubmitBody{
		Name: req.Name,
		JobDefinition: jobExecutionDefinition{
			Type: "Compute",
			Code: req.Code,
		},
	}
	if req.ContextName != "" {
		body.Arguments = map[string]string{"_contextName": req.ContextName}
	}

	_, err = c.do(ctx, "SubmitJobExecutionCode", apiCall{
		method: http.MethodPost,
		path:   "/jobExecution/jobs",
		accept: AcceptJSONError,
		body:   body,
		result: &resp,
	})
	return resp, err
}

// GetJobExecutionJob returns details for a SAS Viya Job Execution job.
func (c *Client) GetJobExecutionJob(ctx context.Context, jobID string) (resp JobExecutionJob, err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetJobExecutionJob", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/jobExecution/jobs/%s", jobID),
		accept: AcceptJSONError,
		result: &resp,
	})
	return resp, err
}

// GetJobExecutionJobs returns Job Execution jobs visible to the caller.
func (c *Client) GetJobExecutionJobs(ctx context.Context, opts ListOptions) (resp JobExecutionJobsResponse, err error) {
	_, err = c.do(ctx, "GetJobExecutionJobs", apiCall{
		method: http.MethodGet,
		path:   "/jobExecution/jobs",
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: &resp,
	})
	return resp, err
}

// UpdateJobExecutionJobState updates the state of a Job Execution job.
//
// SAS Viya documents this as the operation behind cancellation and state
// changes. A DELETE on the job removes the job record, so it is not a
// cancellation call.
func (c *Client) UpdateJobExecutionJobState(ctx context.Context, jobID string, state string) (err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return err
	}
	if err := requireNonEmpty("state", state); err != nil {
		return err
	}

	_, err = c.do(ctx, "UpdateJobExecutionJobState", apiCall{
		method: http.MethodPut,
		path:   c.apiPath("/jobExecution/jobs/%s/state", jobID),
		accept: AcceptTextError,
		query:  map[string]string{"value": state},
	})
	return err
}

// CancelJobExecutionJob cancels a Job Execution job by updating its state.
func (c *Client) CancelJobExecutionJob(ctx context.Context, jobID string) (err error) {
	return c.UpdateJobExecutionJobState(ctx, jobID, "canceled")
}

// GetJobExecutionJobLogInfo retrieves the log for a Job Execution job and
// reports whether it exists. It prefers the documented logLocation member and
// falls back to log entries in results for older deployments.
func (c *Client) GetJobExecutionJobLogInfo(ctx context.Context, jobID string) (info JobExecutionLogInfo, err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return info, err
	}

	job, err := c.GetJobExecutionJob(ctx, jobID)
	if err != nil {
		return info, err
	}
	info.JobID = job.ID
	info.State = job.State

	logURI := strings.TrimSpace(job.LogLocation)
	if logURI == "" {
		logURI = jobExecutionLogURI(job.Results)
	}
	if logURI == "" {
		info.Reason = jobExecutionLogUnavailableReason(job)
		return info, nil
	}

	target, err := c.Resolve(logURI)
	if err != nil {
		return info, err
	}
	// The files-service log resource exposes its bytes at /content. Other
	// providers may already return the content URI, so accept both shapes.
	if !strings.HasSuffix(strings.TrimRight(target.Path, "/"), "/content") {
		target = target.JoinPath("content")
	}
	info.Location = logURI

	resp, err := c.do(ctx, "GetJobExecutionJobLog", apiCall{
		method: http.MethodGet,
		path:   target.String(),
		accept: AcceptJobExecLog,
	})
	if err != nil {
		if IsNotFound(err) {
			info.Reason = "job log is no longer available at the provider log location"
			return info, nil
		}
		if statusCodeIs(err, http.StatusForbidden) {
			return info, fmt.Errorf("read job log: permission denied: %w", err)
		}
		if statusCodeIs(err, http.StatusUnauthorized) {
			return info, fmt.Errorf("read job log: authentication failed: %w", err)
		}
		return info, err
	}

	defer resp.Body.Close()
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return info, fmt.Errorf("failed to read job execution job log: %w", err)
	}
	contentType := strings.ToLower(resp.Header().Get("Content-Type"))
	if strings.Contains(contentType, "json") && looksLikeSASErrorBody(content) {
		return info, fmt.Errorf("read job log: provider returned an error document instead of log text")
	}

	info.Available = true
	info.Content = string(content)
	return info, nil
}

// looksLikeSASErrorBody reports whether a JSON body is a SAS error document.
// A provider may label plain log text with a JSON content type; only an error
// document means the log bytes are not log text.
func looksLikeSASErrorBody(body []byte) bool {
	trimmed := strings.TrimSpace(string(body))
	if !strings.HasPrefix(trimmed, "{") {
		return false
	}
	var payload ErrorResponse
	if json.Unmarshal(body, &payload) != nil {
		return false
	}
	return payload.HTTPStatusCode >= 400 || payload.ErrorCode != nil || payload.ErrorInfo != nil
}

// GetJobExecutionJobLog retrieves the log text for a Job Execution job when available.
//
// Prefer GetJobExecutionJobLogInfo when the caller must distinguish an empty log,
// a log that is not produced yet, and a permission failure.
func (c *Client) GetJobExecutionJobLog(ctx context.Context, jobID string) (string, error) {
	info, err := c.GetJobExecutionJobLogInfo(ctx, jobID)
	if err != nil {
		return "", err
	}
	if info.Available {
		return info.Content, nil
	}
	job, jobErr := c.GetJobExecutionJob(ctx, jobID)
	if jobErr == nil && job.Error != nil && job.Error.Message != "" {
		return fmt.Sprintf("Job %s: %s", job.State, job.Error.Message), nil
	}
	if info.State != "" {
		return fmt.Sprintf("No log available. Job state: %s", info.State), nil
	}
	return "", fmt.Errorf("%w: %s", ErrJobLogUnavailable, info.Reason)
}

func jobExecutionLogUnavailableReason(job JobExecutionJob) string {
	switch strings.ToLower(strings.TrimSpace(job.State)) {
	case "pending", "running", "submitted":
		return "job log not produced yet; the job is still " + job.State
	case "canceled":
		return "job log is not available; the job was canceled"
	default:
		return "job log is not available from this provider"
	}
}

func jobExecutionLogURI(results map[string]string) string {
	keys := make([]string, 0, len(results))
	for key := range results {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if strings.HasSuffix(key, ".log.txt") {
			return results[key]
		}
	}
	for _, key := range keys {
		if strings.HasSuffix(key, ".log") {
			return results[key]
		}
	}
	return ""
}
