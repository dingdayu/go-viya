package viya

import (
	"context"
	"net/http"
	"strings"
)

// GetComputeJobLog returns log lines for a SAS Viya Compute job.
func (c *Client) GetComputeJobLog(ctx context.Context, sessionId string, jobId string) (resp ComputeLogLinesResponse, err error) {
	return c.getComputeLogLines(ctx, "GetComputeJobLog", "log", sessionId, jobId)
}

// GetComputeJobListing returns listing lines for a SAS Viya Compute job.
func (c *Client) GetComputeJobListing(ctx context.Context, sessionId string, jobId string) (resp ComputeLogLinesResponse, err error) {
	return c.getComputeLogLines(ctx, "GetComputeJobListing", "listing", sessionId, jobId)
}

// GetComputeJobLogText returns the job log as plain text.
func (c *Client) GetComputeJobLogText(ctx context.Context, sessionId string, jobId string) (text string, err error) {
	return c.getComputeText(ctx, "GetComputeJobLogText", "log", sessionId, jobId)
}

// GetComputeJobListingText returns the job listing as plain text.
func (c *Client) GetComputeJobListingText(ctx context.Context, sessionId string, jobId string) (text string, err error) {
	return c.getComputeText(ctx, "GetComputeJobListingText", "listing", sessionId, jobId)
}

func (c *Client) getComputeLogLines(ctx context.Context, operation string, endpoint string, sessionId string, jobId string) (resp ComputeLogLinesResponse, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("jobId", jobId); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, operation, apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/sessions/%s/jobs/%s/"+endpoint, sessionId, jobId),
		accept: AcceptCollection,
		result: &resp,
	})
	return resp, err
}

func (c *Client) getComputeText(ctx context.Context, operation string, endpoint string, sessionId string, jobId string) (text string, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return "", err
	}
	if err := requireNonEmpty("jobId", jobId); err != nil {
		return "", err
	}

	resp, err := c.do(ctx, operation, apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/sessions/%s/jobs/%s/"+endpoint, sessionId, jobId),
		accept: AcceptTextError,
	})
	if err != nil {
		return "", err
	}

	return strings.TrimRight(resp.String(), "\n"), nil
}
