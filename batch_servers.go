package viya

import (
	"context"
	"net/http"
	"time"
)

// BatchServer describes a reusable SAS Viya Batch server.
type BatchServer struct {
	ID string `json:"id"`

	CreatedBy         string    `json:"createdBy"`
	CreationTimeStamp time.Time `json:"creationTimeStamp"`
	ModifiedBy        string    `json:"modifiedBy"`
	ModifiedTimeStamp time.Time `json:"modifiedTimeStamp"`

	ContextID   string `json:"contextId"`
	HostName    string `json:"hostName"`
	IsPermanent bool   `json:"isPermanent"`
	ProcessID   string `json:"processId"`
	QueueName   string `json:"queueName"`
	RuleID      string `json:"ruleId"`
	RunServerAs string `json:"runServerAs"`
	State       string `json:"state"`
	Version     int    `json:"version"`
	Links       []Link `json:"links"`
}

// BatchServersResponse is a collection of SAS Viya Batch servers.
type BatchServersResponse = ListResponse[BatchServer]

// GetBatchServersList returns reusable SAS Viya Batch servers visible to the caller.
func (c *Client) GetBatchServersList(ctx context.Context, opts ...ListOptions) (resp BatchServersResponse, err error) {
	_, err = c.do(ctx, "GetBatchServersList", apiCall{
		method: http.MethodGet,
		path:   "/batch/servers",
		accept: AcceptCollection,
		query:  listQuery(firstListOptions(opts)),
		result: &resp,
	})
	return resp, err
}

// GetBatchServerInfo returns details for a reusable SAS Viya Batch server.
func (c *Client) GetBatchServerInfo(ctx context.Context, serverID string) (resp BatchServer, err error) {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetBatchServerInfo", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/batch/servers/%s", serverID),
		accept: AcceptBatchServer,
		result: &resp,
	})
	return resp, err
}

// DeleteBatchServer deletes a reusable SAS Viya Batch server.
func (c *Client) DeleteBatchServer(ctx context.Context, serverID string) (err error) {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return err
	}

	_, err = c.do(ctx, "DeleteBatchServer", apiCall{
		method: http.MethodDelete,
		path:   c.apiPath("/batch/servers/%s", serverID),
		accept: AcceptErrorOnly,
	})
	return err
}
