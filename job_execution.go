package viya

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// JobExecutionError describes an error returned on a SAS Viya Job Execution job.
type JobExecutionError struct {
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
}

// JobExecutionJob describes a SAS Viya Job Execution service job.
type JobExecutionJob struct {
	ID                string             `json:"id"`
	Name              string             `json:"name,omitempty"`
	State             string             `json:"state,omitempty"`
	CreatedBy         string             `json:"createdBy,omitempty"`
	CreationTimeStamp time.Time          `json:"creationTimeStamp,omitempty"`
	ModifiedBy        string             `json:"modifiedBy,omitempty"`
	ModifiedTimeStamp time.Time          `json:"modifiedTimeStamp,omitempty"`
	Results           map[string]string  `json:"results,omitempty"`
	Error             *JobExecutionError `json:"error,omitempty"`
	Links             []Link             `json:"links,omitempty"`
	Version           int                `json:"version,omitempty"`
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

// CancelJobExecutionJob cancels a Job Execution job.
func (c *Client) CancelJobExecutionJob(ctx context.Context, jobID string) (err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return err
	}

	_, err = c.do(ctx, "CancelJobExecutionJob", apiCall{
		method: http.MethodDelete,
		path:   c.apiPath("/jobExecution/jobs/%s", jobID),
		accept: AcceptErrorOnly,
	})
	return err
}

// GetJobExecutionJobLog retrieves the log text for a Job Execution job when available.
func (c *Client) GetJobExecutionJobLog(ctx context.Context, jobID string) (string, error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return "", err
	}

	job, err := c.GetJobExecutionJob(ctx, jobID)
	if err != nil {
		return "", err
	}

	logURI := jobExecutionLogURI(job.Results)
	if logURI == "" {
		if job.Error != nil && job.Error.Message != "" {
			return fmt.Sprintf("Job %s: %s", job.State, job.Error.Message), nil
		}
		return fmt.Sprintf("No log available. Job state: %s", job.State), nil
	}

	target, err := c.Resolve(logURI)
	if err != nil {
		return "", err
	}
	target = target.JoinPath("content")

	resp, err := c.do(ctx, "GetJobExecutionJobLog", apiCall{
		method: http.MethodGet,
		path:   target.String(),
		accept: AcceptJobExecLog,
	})
	if err != nil {
		return "", err
	}

	defer resp.Body.Close()
	content, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("failed to read job execution job log: %w", err)
	}

	return string(content), nil
}

func jobExecutionLogURI(results map[string]string) string {
	for key, value := range results {
		if strings.HasSuffix(key, ".log.txt") {
			return value
		}
	}
	for key, value := range results {
		if strings.HasSuffix(key, ".log") {
			return value
		}
	}
	return ""
}
