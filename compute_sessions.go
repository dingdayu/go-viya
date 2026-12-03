package viya

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// ComputeSession describes a SAS Viya Compute session.
type ComputeSession struct {
	ID                   string                    `json:"id"`
	Name                 string                    `json:"name"`
	Description          string                    `json:"description"`
	State                string                    `json:"state"`
	Owner                string                    `json:"owner"`
	ServerID             string                    `json:"serverId"`
	ServiceAPIVersion    int                       `json:"serviceAPIVersion"`
	SessionConditionCode int                       `json:"sessionConditionCode"`
	StateElapsedTime     int                       `json:"stateElapsedTime"`
	Environment          *ComputeEnvironment       `json:"environment,omitempty"`
	Attributes           map[string]any            `json:"attributes,omitempty"`
	Resources            []ComputeExternalResource `json:"resources,omitempty"`
	LogStatistics        *ComputeOutputStatistics  `json:"logStatistics,omitempty"`
	ListingStatistics    *ComputeOutputStatistics  `json:"listingStatistics,omitempty"`
	CreationTimeStamp    time.Time                 `json:"creationTimeStamp"`
	Version              int                       `json:"version"`
	Links                []Link                    `json:"links"`
	// ETag is the current resource ETag from the response, when provided.
	ETag string `json:"-"`
}

// ComputeSessionsResponse is a collection of SAS Viya Compute sessions.
type ComputeSessionsResponse = ListResponse[ComputeSession]

// CreateComputeSessionRequest is the request body for creating a Compute session.
type CreateComputeSessionRequest struct {
	Version     int                       `json:"version,omitempty"`
	Name        string                    `json:"name,omitempty"`
	Description string                    `json:"description,omitempty"`
	Attributes  map[string]any            `json:"attributes,omitempty"`
	Environment *ComputeEnvironment       `json:"environment,omitempty"`
	Resources   []ComputeExternalResource `json:"resources,omitempty"`
}

// CreateComputeSession creates a Compute session from the specified context definition.
func (c *Client) CreateComputeSession(ctx context.Context, contextID string, req CreateComputeSessionRequest) (resp ComputeSession, err error) {
	if err := requireNonEmpty("contextID", contextID); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "CreateComputeSession", apiCall{
		method: http.MethodPost,
		path:   c.apiPath("/compute/contexts/%s/sessions", contextID),
		accept: AcceptComputeSession,
		body:   req,
		result: &resp,
	})
	return resp, err
}

// GetComputeSessionsList returns active SAS Viya Compute sessions visible to the caller.
func (c *Client) GetComputeSessionsList(ctx context.Context, opts ...ListOptions) (resp ComputeSessionsResponse, err error) {
	_, err = c.do(ctx, "GetComputeSessionsList", apiCall{
		method:  http.MethodGet,
		path:    "/compute/sessions",
		accept:  AcceptCollection,
		query:   listQuery(firstListOptions(opts)),
		headers: map[string]string{"Accept-Item": "application/vnd.sas.compute.session+json"},
		result:  &resp,
	})
	return resp, err
}

// GetComputeSessionInfo returns information about a SAS Viya Compute session.
func (c *Client) GetComputeSessionInfo(ctx context.Context, sessionId string) (resp ComputeSession, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return resp, err
	}

	httpResp, err := c.do(ctx, "GetComputeSessionInfo", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/sessions/%s", sessionId),
		accept: AcceptComputeSession,
		result: &resp,
	})
	if err != nil {
		return resp, err
	}
	resp.ETag = httpResp.Header().Get("ETag")
	return resp, nil
}

// DeleteComputeSession deletes a SAS Viya Compute session.
func (c *Client) DeleteComputeSession(ctx context.Context, sessionId string) (err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return err
	}

	_, err = c.do(ctx, "DeleteComputeSession", apiCall{
		method: http.MethodDelete,
		path:   c.apiPath("/compute/sessions/%s", sessionId),
		accept: AcceptErrorOnly,
	})
	return err
}

// GetComputeSessionState returns the plain-text state for a SAS Viya Compute session.
func (c *Client) GetComputeSessionState(ctx context.Context, sessionId string) (state string, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return "", err
	}

	resp, err := c.do(ctx, "GetComputeSessionState", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/sessions/%s/state", sessionId),
		accept: AcceptTextError,
	})
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(resp.String()), nil
}

// SetComputeSessionState updates the state of a SAS Viya Compute session.
//
// SAS Viya requires the current ETag in ifMatch for this operation.
func (c *Client) SetComputeSessionState(ctx context.Context, sessionId string, state string, opts ...RequestOption) (newState string, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return "", err
	}

	resp, err := c.do(ctx, "SetComputeSessionState", apiCall{
		method:  http.MethodPut,
		path:    c.apiPath("/compute/sessions/%s/state", sessionId),
		accept:  AcceptTextError,
		ifMatch: applyRequestOptions(opts).ifMatch,
		query:   map[string]string{"value": state},
	})
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(resp.String()), nil
}

// CancelComputeSession requests cancellation of running work in a SAS Viya Compute session.
func (c *Client) CancelComputeSession(ctx context.Context, sessionId string, opts ...RequestOption) (state string, err error) {
	if err := requireNonEmpty("sessionId", sessionId); err != nil {
		return "", err
	}

	return c.SetComputeSessionState(ctx, sessionId, "canceled", opts...)
}
