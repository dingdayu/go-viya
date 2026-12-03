package viya

import (
	"bytes"
	"context"
	"io"
	"net/http"

	resty "resty.dev/v3"
)

// SAS Viya CAS Management API reference:
// https://developer.sas.com/rest-apis/casManagement

// UploadCSVToCASTable uploads CSV data into a CAS table.
//
// The CSV data should include a header row. The target table is created in
// caslibName on serverID using the supplied tableName.
func (c *Client) UploadCSVToCASTable(ctx context.Context, serverID string, caslibName string, tableName string, csv []byte) (resp CASTable, err error) {
	if serverID == "" {
		return resp, &InvalidParameterError{Parameter: "serverID", Reason: "must not be empty"}
	}
	if caslibName == "" {
		return resp, &InvalidParameterError{Parameter: "caslibName", Reason: "must not be empty"}
	}
	if tableName == "" {
		return resp, &InvalidParameterError{Parameter: "tableName", Reason: "must not be empty"}
	}

	return c.UploadCSVToCASTableFromReader(ctx, serverID, caslibName, tableName, bytes.NewReader(csv))
}

// UploadCSVToCASTableFromReader uploads CSV data from r into a CAS table.
//
// The CSV data should include a header row. The target table is created in
// caslibName on serverID using the supplied tableName.
func (c *Client) UploadCSVToCASTableFromReader(ctx context.Context, serverID string, caslibName string, tableName string, r io.Reader) (resp CASTable, err error) {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("caslibName", caslibName); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("tableName", tableName); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "UploadCSVToCASTableFromReader", apiCall{
		method: http.MethodPost,
		path:   c.apiPath("/casManagement/servers/%s/caslibs/%s/tables", serverID, caslibName),
		accept: AcceptJSONError,
		prepare: func(req *resty.Request) {
			req.SetMultipartFormData(map[string]string{
				"tableName":         tableName,
				"format":            "csv",
				"containsHeaderRow": "true",
			}).SetMultipartField("file", "data.csv", "text/csv", r)
		},
		result: &resp,
	})
	return resp, err
}

// PromoteCASTable promotes a CAS table to global scope.
//
// A promoted table is visible outside the session that created it.
func (c *Client) PromoteCASTable(ctx context.Context, serverID string, caslibName string, tableName string) (resp CASTable, err error) {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("caslibName", caslibName); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("tableName", tableName); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "PromoteCASTable", apiCall{
		method: http.MethodPost,
		path:   c.apiPath("/casManagement/servers/%s/caslibs/%s/tables/%s", serverID, caslibName, tableName),
		accept: AcceptJSONError,
		body:   map[string]any{"scope": "global"},
		result: &resp,
	})
	return resp, err
}
