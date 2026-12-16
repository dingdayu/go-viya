package viya

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/dingdayu/go-viya/internal/rest"
)

// DefaultJobExecutionLogLimit is the default local byte limit used by
// GetJobExecutionJobLogInfo. Callers that need a different bound should use
// GetJobExecutionJobLogInfoBounded.
const DefaultJobExecutionLogLimit int64 = 4 << 20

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

// JobExecutionLogStatus classifies the outcome of a Job Execution log lookup.
type JobExecutionLogStatus string

// JobLogAvailable and the other JobExecutionLogStatus values classify Job
// Execution log lookup outcomes.
const (
	JobLogAvailable          JobExecutionLogStatus = "available"
	JobLogEmpty              JobExecutionLogStatus = "empty"
	JobLogNotGenerated       JobExecutionLogStatus = "not_generated"
	JobLogMissing            JobExecutionLogStatus = "missing"
	JobLogPermissionDenied   JobExecutionLogStatus = "permission_denied"
	JobLogAuthenticationFail JobExecutionLogStatus = "authentication_failed"
	JobLogTooLarge           JobExecutionLogStatus = "too_large"
	JobLogPartial            JobExecutionLogStatus = "partial"
	JobLogUnexpectedContent  JobExecutionLogStatus = "unexpected_content"
	JobLogUnavailable        JobExecutionLogStatus = "unavailable"
)

// JobExecutionLogInfo describes whether a Job Execution log is readable and
// provides wire integrity metadata for the read.
//
// Available is false when the provider has not produced a log yet or the log
// is no longer retrievable. Permission failures, unsafe links, HTML/login
// pages, error documents, partial responses, truncation, and over-limit bodies
// are returned as errors while Status still classifies the failure. Content is
// only populated for a complete, verified log body.
type JobExecutionLogInfo struct {
	JobID          string                `json:"jobId,omitempty"`
	State          string                `json:"state,omitempty"`
	Location       string                `json:"location,omitempty"`
	Status         JobExecutionLogStatus `json:"status,omitempty"`
	Available      bool                  `json:"available"`
	Content        string                `json:"content,omitempty"`
	Reason         string                `json:"reason,omitempty"`
	ContentType    string                `json:"contentType,omitempty"`
	ContentLength  int64                 `json:"contentLength,omitempty"`
	BytesRead      int64                 `json:"bytesRead,omitempty"`
	BytesLimit     int64                 `json:"bytesLimit,omitempty"`
	ContentRange   string                `json:"contentRange,omitempty"`
	ETag           string                `json:"etag,omitempty"`
	Complete       bool                  `json:"complete,omitempty"`
	ResolvedTarget string                `json:"resolvedTarget,omitempty"`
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
		method:  http.MethodPost,
		path:    "/jobExecution/jobs",
		accept:  AcceptJSONError,
		body:    body,
		result:  &resp,
		noRetry: true,
	})
	return resp, err
}

// JobExecutionSubmitReceipt records the verifiable result of one Job Execution
// submission. Submission is not retried and is not guaranteed to be idempotent.
type JobExecutionSubmitReceipt struct {
	Outcome    SubmissionOutcome
	JobID      string
	Location   string
	RequestID  string
	StatusCode int
	Job        JobExecutionJob
}

// SubmitJobExecutionCodeWithReceipt submits SAS code as a Job Execution job and
// returns a typed receipt distinguishing local validation failure, explicit 4xx
// rejection (408 is unknown), acceptance, and an unknown result. It never
// retries the POST.
func (c *Client) SubmitJobExecutionCodeWithReceipt(ctx context.Context, req SubmitJobExecutionCodeRequest) (receipt JobExecutionSubmitReceipt, err error) {
	if strings.TrimSpace(req.Code) == "" {
		receipt.Outcome = SubmissionNotSent
		return receipt, &InvalidParameterError{Parameter: "code", Reason: "must not be empty"}
	}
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

	var job JobExecutionJob
	httpResp, callErr := c.do(ctx, "SubmitJobExecutionCodeWithReceipt", apiCall{
		method:  http.MethodPost,
		path:    "/jobExecution/jobs",
		accept:  AcceptJSONError,
		body:    body,
		result:  &job,
		noRetry: true,
	})
	return c.finishJobExecutionReceipt("SubmitJobExecutionCodeWithReceipt", job, httpResp, callErr)
}

func (c *Client) finishJobExecutionReceipt(operation string, job JobExecutionJob, httpResp *rest.Response, callErr error) (receipt JobExecutionSubmitReceipt, err error) {
	receipt.Outcome = SubmissionUnknown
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
		return receipt, fmt.Errorf("viya: %s: HTTP %d response did not include the created job ID", operation, receipt.StatusCode)
	}
	receipt.Outcome = SubmissionSucceeded
	return receipt, nil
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
// reports whether it exists. It prefers the documented logLocation member, then
// a same-origin GET log link, and falls back to log entries in results for
// older deployments.
//
// The read is bounded by DefaultJobExecutionLogLimit. New callers that need a
// chosen limit should use GetJobExecutionJobLogInfoBounded.
func (c *Client) GetJobExecutionJobLogInfo(ctx context.Context, jobID string) (info JobExecutionLogInfo, err error) {
	return c.GetJobExecutionJobLogInfoBounded(ctx, jobID, DefaultJobExecutionLogLimit)
}

// GetJobExecutionJobLogInfoBounded retrieves the log for a Job Execution job
// while reading at most maxBytes from the provider response. It returns media
// type, advertised length, bytes read, range metadata, and completeness. HTML
// login pages, error documents, unsolicited 206/Content-Range responses,
// truncation, and over-limit bodies are rejected instead of being reported as
// normal log text.
func (c *Client) GetJobExecutionJobLogInfoBounded(ctx context.Context, jobID string, maxBytes int64) (info JobExecutionLogInfo, err error) {
	if err := requireNonEmpty("jobID", jobID); err != nil {
		return info, err
	}
	if maxBytes <= 0 {
		return info, &InvalidParameterError{Parameter: "maxBytes", Reason: "must be greater than zero"}
	}
	info.BytesLimit = maxBytes

	job, err := c.GetJobExecutionJob(ctx, jobID)
	if err != nil {
		return info, err
	}
	info.JobID = job.ID
	info.State = job.State

	logURI, linkMethod, err := jobExecutionLogLocation(job)
	if err != nil {
		return info, err
	}
	if logURI == "" {
		info.Status = jobExecutionLogUnavailableStatus(job)
		info.Reason = jobExecutionLogUnavailableReason(job)
		return info, nil
	}
	if linkMethod != "" && !strings.EqualFold(strings.TrimSpace(linkMethod), http.MethodGet) {
		return info, fmt.Errorf("%w: job log link method %q is not allowed", ErrUnsafeLink, linkMethod)
	}

	target, err := c.Resolve(logURI)
	if err != nil {
		return info, err
	}
	target = jobExecutionLogContentURL(target)
	info.Location = logURI
	info.ResolvedTarget = target.String()

	resp, err := c.do(ctx, "GetJobExecutionJobLog", apiCall{
		method:     http.MethodGet,
		path:       target.String(),
		accept:     AcceptJobExecLog,
		rawBody:    true,
		noRedirect: true,
	})
	if err != nil {
		if IsNotFound(err) {
			info.Status = JobLogMissing
			info.Reason = "job log is no longer available at the provider log location"
			return info, nil
		}
		if statusCodeIs(err, http.StatusForbidden) {
			info.Status = JobLogPermissionDenied
			info.Reason = "permission denied"
			return info, fmt.Errorf("read job log: permission denied: %w", err)
		}
		if statusCodeIs(err, http.StatusUnauthorized) {
			info.Status = JobLogAuthenticationFail
			info.Reason = "authentication failed"
			return info, fmt.Errorf("read job log: authentication failed: %w", err)
		}
		if apiErr, ok := AsAPIError(err); ok && apiErr.StatusCode >= 300 && apiErr.StatusCode < 400 {
			info.Status = JobLogUnexpectedContent
			info.Reason = "provider redirected the log request"
			return info, fmt.Errorf("%w: read job log: %w", ErrUnexpectedContent, err)
		}
		return info, err
	}

	content, contentInfo, readErr := readBoundedContent(resp, maxBytes)
	info.ContentType = contentInfo.ContentType
	info.ContentLength = contentInfo.ContentLength
	info.BytesRead = contentInfo.BytesRead
	info.ContentRange = contentInfo.ContentRange
	info.ETag = contentInfo.ETag
	info.Complete = contentInfo.Complete

	if readErr != nil {
		switch {
		case errors.Is(readErr, ErrUnexpectedPartialContent):
			info.Status = JobLogPartial
			info.Reason = "provider returned partial content"
			return info, fmt.Errorf("read job log: %w", readErr)
		case errors.Is(readErr, ErrContentTooLarge):
			info.Status = JobLogTooLarge
			info.Reason = "job log exceeds the local byte limit"
			return info, fmt.Errorf("read job log: %w", readErr)
		case errors.Is(readErr, ErrContentTruncated):
			info.Status = JobLogPartial
			info.Reason = "provider response was truncated"
			return info, fmt.Errorf("read job log: %w", readErr)
		case errors.Is(readErr, ErrUnexpectedContent):
			info.Status = JobLogUnexpectedContent
			info.Reason = "provider returned an unexpected response"
			return info, fmt.Errorf("read job log: %w", readErr)
		default:
			if info.ContentLength >= 0 && info.BytesRead < info.ContentLength {
				info.Status = JobLogPartial
				info.Reason = "job log read stopped before the advertised length"
			}
			return info, fmt.Errorf("read job log: %w", readErr)
		}
	}

	if isHTMLMediaType(info.ContentType) || looksLikeHTMLBody(content) {
		info.Status = JobLogUnexpectedContent
		info.Reason = "provider returned HTML instead of log text"
		return info, fmt.Errorf("%w: read job log: provider returned HTML instead of log text", ErrUnexpectedContent)
	}
	if looksLikeSASErrorBody(content) {
		info.Status = JobLogUnexpectedContent
		info.Reason = "provider returned an error document instead of log text"
		return info, fmt.Errorf("%w: read job log: provider returned an error document instead of log text", ErrUnexpectedContent)
	}
	if len(content) == 0 {
		info.Status = JobLogEmpty
		info.Available = true
		info.Complete = true
		info.Reason = "job log is empty"
		return info, nil
	}

	info.Status = JobLogAvailable
	info.Available = true
	info.Content = string(content)
	return info, nil
}

func jobExecutionLogLocation(job JobExecutionJob) (string, string, error) {
	if location := strings.TrimSpace(job.LogLocation); location != "" {
		return location, "", nil
	}
	for _, link := range job.Links {
		if !strings.EqualFold(strings.TrimSpace(link.Rel), "log") {
			continue
		}
		href := strings.TrimSpace(link.Href)
		if href == "" {
			href = strings.TrimSpace(link.URI)
		}
		if href == "" {
			return "", "", fmt.Errorf("%w: job log link has no href or uri", ErrUnsafeLink)
		}
		return href, strings.TrimSpace(link.Method), nil
	}
	return jobExecutionLogURI(job.Results), "", nil
}

// jobExecutionLogContentURL appends /content only for a Files Service resource
// URI. A provider that already returns a content URI, or a non-Files provider
// URI, is read as provided.
func jobExecutionLogContentURL(target *url.URL) *url.URL {
	trimmed := strings.TrimRight(target.Path, "/")
	if strings.HasSuffix(trimmed, "/content") {
		return target
	}
	const filesPrefix = "/files/files/"
	idx := strings.LastIndex(trimmed, filesPrefix)
	if idx < 0 {
		return target
	}
	rest := trimmed[idx+len(filesPrefix):]
	if rest == "" || strings.Contains(rest, "/") {
		return target
	}
	out := *target
	out.Path = trimmed + "/content"
	if target.RawPath != "" {
		out.RawPath = strings.TrimRight(target.RawPath, "/") + "/content"
	}
	return &out
}

func jobExecutionLogUnavailableStatus(job JobExecutionJob) JobExecutionLogStatus {
	switch strings.ToLower(strings.TrimSpace(job.State)) {
	case "pending", "running", "submitted":
		return JobLogNotGenerated
	case "canceled":
		return JobLogMissing
	default:
		return JobLogUnavailable
	}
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
	return payload.HTTPStatusCode >= 400 || payload.ErrorCode != nil || payload.ErrorInfo != nil || strings.TrimSpace(payload.Message) != ""
}

// GetJobExecutionJobLog retrieves the log text for a Job Execution job when available.
//
// Deprecated: use GetJobExecutionJobLogInfoBounded or
// GetJobExecutionJobLogInfo so callers can inspect status, integrity, and
// availability instead of receiving human-readable placeholder text as a log.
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
