package viya

import (
	"context"
	"net/http"
)

// SAS Viya CAS Management API reference:
// https://developer.sas.com/rest-apis/casManagement

// LoadCASTableToMemory loads a table from a CAS library into memory.
//
// serverID identifies the CAS server. caslibName and tableName identify the CAS
// library and table. replace controls whether an existing in-memory table can be
// replaced, and scope is passed to the CAS Management API state-change request.
func (c *Client) LoadCASTableToMemory(ctx context.Context, serverID string, caslibName string, tableName string, replace bool, scope string) error {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return err
	}
	if err := requireNonEmpty("caslibName", caslibName); err != nil {
		return err
	}
	if err := requireNonEmpty("tableName", tableName); err != nil {
		return err
	}

	_, err := c.do(ctx, "LoadCASTableToMemory", apiCall{
		method: http.MethodPut,
		path:   c.apiPath("/casManagement/servers/%s/caslibs/%s/tables/%s/state", serverID, caslibName, tableName),
		accept: AcceptJSONError,
		query:  map[string]string{"value": "loaded"},
		body: map[string]any{
			"outputCaslibName": caslibName,
			"outputTableName":  tableName,
			"replace":          replace,
			"scope":            scope,
		},
	})
	return err
}

// UnloadCASTableFromMemory unloads a table from CAS memory.
//
// In SAS Visual Analytics workflows, unloading a table can let reports reload
// the latest source data the next time they access the table.
func (c *Client) UnloadCASTableFromMemory(ctx context.Context, serverID string, caslibName string, tableName string) error {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return err
	}
	if err := requireNonEmpty("caslibName", caslibName); err != nil {
		return err
	}
	if err := requireNonEmpty("tableName", tableName); err != nil {
		return err
	}

	_, err := c.do(ctx, "UnloadCASTableFromMemory", apiCall{
		method: http.MethodPut,
		path:   c.apiPath("/casManagement/servers/%s/caslibs/%s/tables/%s/state", serverID, caslibName, tableName),
		accept: AcceptJSONError,
		query:  map[string]string{"value": "unloaded"},
	})
	return err
}
