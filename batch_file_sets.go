package viya

import (
	"context"
	"net/http"
	"time"
)

// BatchFileSet describes a SAS Viya Batch file set.
//
// File sets group input, output, list, and log files associated with batch jobs.
type BatchFileSet struct {
	ID string `json:"id"`

	CreatedBy         string    `json:"createdBy"`
	CreationTimeStamp time.Time `json:"creationTimeStamp"`
	ModifiedBy        string    `json:"modifiedBy"`
	ModifiedTimeStamp time.Time `json:"modifiedTimeStamp"`

	ContextID string `json:"contextId"`
	Version   int    `json:"version"`
	Links     []Link `json:"links"`
}

// BatchFileSetsResponse is a collection of SAS Viya Batch file sets.
type BatchFileSetsResponse = ListResponse[BatchFileSet]

// GetBatchFileSetsList returns the available SAS Viya Batch file sets.
func (c *Client) GetBatchFileSetsList(ctx context.Context, opts ...ListOptions) (resp BatchFileSetsResponse, err error) {
	_, err = c.do(ctx, "GetBatchFileSets", apiCall{
		method: http.MethodGet,
		path:   "/batch/fileSets",
		accept: AcceptCollection,
		query:  listQuery(firstListOptions(opts)),
		result: &resp,
	})
	return resp, err
}

// GetBatchFileSetsInfo returns metadata for a single SAS Viya Batch file set.
func (c *Client) GetBatchFileSetsInfo(ctx context.Context, id string) (resp BatchFileSet, err error) {
	if err := requireNonEmpty("id", id); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetBatchFileSetsInfo", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/batch/fileSets/%s", id),
		accept: AcceptBatchFileSet,
		result: &resp,
	})
	return resp, err
}

// CreateBatchFileSet creates a SAS Viya Batch file set for the supplied context ID.
func (c *Client) CreateBatchFileSet(ctx context.Context, contextId string) (resp BatchFileSet, err error) {
	if err := requireNonEmpty("contextId", contextId); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "CreateBatchFileSet", apiCall{
		method: http.MethodPost,
		path:   "/batch/fileSets",
		accept: AcceptBatchFileSet,
		body:   map[string]any{"contextId": contextId},
		result: &resp,
	})
	return resp, err
}

// DeleteBatchFileSet deletes a SAS Viya Batch file set.
//
// SAS Viya can reject deletion with HTTP 409 when the file set is still referenced
// by another resource, such as a job.
func (c *Client) DeleteBatchFileSet(ctx context.Context, fileSetId string) (err error) {
	if err := requireNonEmpty("fileSetId", fileSetId); err != nil {
		return err
	}

	_, err = c.do(ctx, "DeleteBatchFileSet", apiCall{
		method: http.MethodDelete,
		path:   c.apiPath("/batch/fileSets/%s", fileSetId),
		accept: AcceptErrorOnly,
	})
	return err
}
