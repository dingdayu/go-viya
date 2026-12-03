package viya

import (
	"context"
	"net/http"
	"time"
)

// ComputeContext describes a SAS Viya Compute context definition.
type ComputeContext struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	LaunchType  string `json:"launchType"`
	QueueName   string `json:"queueName"`

	LaunchContext     map[string]any            `json:"launchContext,omitempty"`
	Attributes        map[string]any            `json:"attributes,omitempty"`
	MediaTypeMap      map[string]string         `json:"mediaTypeMap,omitempty"`
	Resources         []ComputeExternalResource `json:"resources,omitempty"`
	Environment       *ComputeEnvironment       `json:"environment,omitempty"`
	CreatedBy         string                    `json:"createdBy"`
	CreationTimeStamp time.Time                 `json:"creationTimeStamp"`
	ModifiedBy        string                    `json:"modifiedBy"`
	ModifiedTimeStamp time.Time                 `json:"modifiedTimeStamp"`
	Version           int                       `json:"version"`
	Links             []Link                    `json:"links"`
}

// ComputeContextsResponse is a collection of SAS Viya Compute contexts.
type ComputeContextsResponse = ListResponse[ComputeContext]

// GetComputeContexts returns available SAS Viya Compute context definitions.
func (c *Client) GetComputeContexts(ctx context.Context, opts ...ListOptions) (resp ComputeContextsResponse, err error) {
	_, err = c.do(ctx, "GetComputeContexts", apiCall{
		method:  http.MethodGet,
		path:    "/compute/contexts",
		accept:  AcceptCollection,
		query:   listQuery(firstListOptions(opts)),
		headers: map[string]string{"Accept-Item": "application/vnd.sas.compute.context+json"},
		result:  &resp,
	})
	return resp, err
}

// GetComputeContextInfo returns a single SAS Viya Compute context definition.
func (c *Client) GetComputeContextInfo(ctx context.Context, contextID string) (resp ComputeContext, err error) {
	if err := requireNonEmpty("contextID", contextID); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetComputeContextInfo", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/contexts/%s", contextID),
		accept: AcceptComputeContext,
		result: &resp,
	})
	return resp, err
}
