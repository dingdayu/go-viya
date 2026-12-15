package viya

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// GetComputeJobLog returns log lines for a SAS Viya Compute job.
func (c *Client) GetComputeJobLog(ctx context.Context, sessionId string, jobId string) (resp ComputeLogLinesResponse, err error) {
	return c.getComputeLogLines(ctx, "GetComputeJobLog", "log", sessionId, jobId)
}

// GetComputeJobLogPage returns one page of log lines for a SAS Viya Compute job.
func (c *Client) GetComputeJobLogPage(ctx context.Context, sessionId string, jobId string, opts ListOptions) (resp ComputeLogLinesResponse, err error) {
	return c.getComputeOutputLinesPage(ctx, "GetComputeJobLogPage", "log", sessionId, jobId, opts)
}

// GetComputeJobListing returns listing lines for a SAS Viya Compute job.
func (c *Client) GetComputeJobListing(ctx context.Context, sessionId string, jobId string) (resp ComputeLogLinesResponse, err error) {
	return c.getComputeLogLines(ctx, "GetComputeJobListing", "listing", sessionId, jobId)
}

// GetComputeJobListingPage returns one page of listing lines for a SAS Viya Compute job.
func (c *Client) GetComputeJobListingPage(ctx context.Context, sessionId string, jobId string, opts ListOptions) (resp ComputeLogLinesResponse, err error) {
	return c.getComputeOutputLinesPage(ctx, "GetComputeJobListingPage", "listing", sessionId, jobId, opts)
}

// ComputeOutputPage includes the collection and the wire presence of its count.
// CountPresent is true for an explicit count, including null. CountNull is true
// only for an explicit null. A numeric zero has CountPresent set and CountNull clear.
type ComputeOutputPage struct {
	ComputeLogLinesResponse
	CountPresent bool `json:"-"`
	CountNull    bool `json:"-"`
}

// GetComputeJobLogPageWithMetadata returns a log page and its count presence.
func (c *Client) GetComputeJobLogPageWithMetadata(ctx context.Context, sessionID, jobID string, opts ListOptions) (ComputeOutputPage, error) {
	return c.getComputeOutputPageWithMetadata(ctx, "GetComputeJobLogPageWithMetadata", "log", sessionID, jobID, opts)
}

// GetComputeJobListingPageWithMetadata returns a listing page and its count presence.
func (c *Client) GetComputeJobListingPageWithMetadata(ctx context.Context, sessionID, jobID string, opts ListOptions) (ComputeOutputPage, error) {
	return c.getComputeOutputPageWithMetadata(ctx, "GetComputeJobListingPageWithMetadata", "listing", sessionID, jobID, opts)
}

func (c *Client) getComputeOutputPageWithMetadata(ctx context.Context, operation, endpoint, sessionID, jobID string, opts ListOptions) (ComputeOutputPage, error) {
	var wire struct {
		ComputeLogLinesResponse
		Count json.RawMessage `json:"count"`
	}
	if err := c.getComputeOutputPage(ctx, operation, endpoint, sessionID, jobID, opts, &wire); err != nil {
		return ComputeOutputPage{}, err
	}
	page := ComputeOutputPage{
		ComputeLogLinesResponse: wire.ComputeLogLinesResponse,
		CountPresent:            wire.Count != nil,
		CountNull:               string(wire.Count) == "null",
	}
	if page.CountPresent && !page.CountNull {
		if err := json.Unmarshal(wire.Count, &page.Count); err != nil {
			return ComputeOutputPage{}, fmt.Errorf("viya: %s: decode count: %w", operation, err)
		}
	}
	return page, nil
}

// GetComputeJobLogText returns the job log as plain text.
func (c *Client) GetComputeJobLogText(ctx context.Context, sessionId string, jobId string) (text string, err error) {
	text, _, err = c.GetComputeJobLogTextInfo(ctx, sessionId, jobId)
	return text, err
}

// GetComputeJobLogTextInfo returns the job log and its response media type.
func (c *Client) GetComputeJobLogTextInfo(ctx context.Context, sessionId string, jobId string) (text string, contentType string, err error) {
	return c.getComputeText(ctx, "GetComputeJobLogText", "log", sessionId, jobId)
}

// GetComputeJobListingText returns the job listing as plain text.
func (c *Client) GetComputeJobListingText(ctx context.Context, sessionId string, jobId string) (text string, err error) {
	text, _, err = c.GetComputeJobListingTextInfo(ctx, sessionId, jobId)
	return text, err
}

// GetComputeJobListingTextInfo returns the job listing and its response media type.
func (c *Client) GetComputeJobListingTextInfo(ctx context.Context, sessionId string, jobId string) (text string, contentType string, err error) {
	return c.getComputeText(ctx, "GetComputeJobListingText", "listing", sessionId, jobId)
}

func (c *Client) getComputeLogLines(ctx context.Context, operation string, endpoint string, sessionId string, jobId string) (resp ComputeLogLinesResponse, err error) {
	return c.getComputeOutputLinesPage(ctx, operation, endpoint, sessionId, jobId, ListOptions{})
}

func (c *Client) getComputeOutputLinesPage(ctx context.Context, operation string, endpoint string, sessionId string, jobId string, opts ListOptions) (resp ComputeLogLinesResponse, err error) {
	err = c.getComputeOutputPage(ctx, operation, endpoint, sessionId, jobId, opts, &resp)
	return resp, err
}

func (c *Client) getComputeOutputPage(ctx context.Context, operation, endpoint, sessionID, jobID string, opts ListOptions, result any) error {
	if err := requireNonEmpty("sessionId", sessionID); err != nil {
		return err
	}
	if err := requireNonEmpty("jobId", jobID); err != nil {
		return err
	}

	_, err := c.do(ctx, operation, apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/sessions/%s/jobs/%s/"+endpoint, sessionID, jobID),
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: result,
	})
	return err
}

func (c *Client) getComputeText(ctx context.Context, operation string, endpoint string, sessionId string, jobId string) (text string, contentType string, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return "", "", err
	}
	if err := requireNonEmpty("jobId", jobId); err != nil {
		return "", "", err
	}

	resp, err := c.do(ctx, operation, apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/sessions/%s/jobs/%s/"+endpoint, sessionId, jobId),
		accept: AcceptTextError,
	})
	if err != nil {
		return "", "", err
	}

	contentType = resp.Header().Get("Content-Type")
	return strings.TrimRight(resp.String(), "\n"), contentType, nil
}
