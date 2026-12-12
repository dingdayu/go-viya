package viya

import (
	"context"
	"fmt"
	"net/http"
)

// ListOptions configures SAS Viya collection paging.
type ListOptions struct {
	Start int
	Limit int
}

// CASServer describes a CAS server returned by the CAS Management API.
type CASServer struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Version     int    `json:"version,omitempty"`
	Links       []Link `json:"links,omitempty"`
}

// CASServersResponse is a collection of SAS Viya CAS servers.
type CASServersResponse = ListResponse[CASServer]

// CASLib describes a CAS library returned by the CAS Management API.
type CASLib struct {
	Name        string `json:"name"`
	Type        string `json:"type,omitempty"`
	Description string `json:"description,omitempty"`
	Version     int    `json:"version,omitempty"`
	Links       []Link `json:"links,omitempty"`
}

// CASLibsResponse is a collection of SAS Viya CAS libraries.
type CASLibsResponse = ListResponse[CASLib]

// CASTable describes a CAS table returned by the CAS Management API.
type CASTable struct {
	Name        string `json:"name"`
	CaslibName  string `json:"caslibName,omitempty"`
	RowCount    int64  `json:"rowCount,omitempty"`
	ColumnCount int    `json:"columnCount,omitempty"`
	Scope       string `json:"scope,omitempty"`
	SourceName  string `json:"sourceName,omitempty"`
	Version     int    `json:"version,omitempty"`
	Links       []Link `json:"links,omitempty"`
}

// CASTablesResponse is a collection of SAS Viya CAS tables.
type CASTablesResponse = ListResponse[CASTable]

// CASTableColumn describes a CAS table column.
type CASTableColumn struct {
	Name      string `json:"name"`
	Type      string `json:"type,omitempty"`
	RawLength int    `json:"rawLength,omitempty"`
	Length    int    `json:"length,omitempty"`
	Label     string `json:"label,omitempty"`
	Format    string `json:"format,omitempty"`
	Index     int    `json:"index,omitempty"`
}

// CASTableColumnsResponse is a collection of SAS Viya CAS table columns.
type CASTableColumnsResponse = ListResponse[CASTableColumn]

// CASTableRowsResponse contains sample rows from a CAS table.
type CASTableRowsResponse struct {
	Columns []string         `json:"columns"`
	Rows    []map[string]any `json:"rows"`
	Count   int              `json:"count"`
	Start   int              `json:"start"`
	Limit   int              `json:"limit"`
}

// GetCASServers returns CAS servers visible to the caller.
func (c *Client) GetCASServers(ctx context.Context, opts ListOptions) (resp CASServersResponse, err error) {
	_, err = c.do(ctx, "GetCASServers", apiCall{
		method: http.MethodGet,
		path:   "/casManagement/servers",
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: &resp,
	})
	return resp, err
}

// GetCASLibs returns CAS libraries for a CAS server.
func (c *Client) GetCASLibs(ctx context.Context, serverID string, opts ListOptions) (resp CASLibsResponse, err error) {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetCASLibs", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/casManagement/servers/%s/caslibs", serverID),
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: &resp,
	})
	return resp, err
}

// GetCASLibInfo returns metadata for one CAS library.
func (c *Client) GetCASLibInfo(ctx context.Context, serverID string, caslibName string) (resp CASLib, err error) {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("caslibName", caslibName); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetCASLibInfo", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/casManagement/servers/%s/caslibs/%s", serverID, caslibName),
		accept: AcceptJSONError,
		result: &resp,
	})
	return resp, err
}

// GetCASTables returns tables in a CAS library.
func (c *Client) GetCASTables(ctx context.Context, serverID string, caslibName string, opts ListOptions) (resp CASTablesResponse, err error) {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("caslibName", caslibName); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetCASTables", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/casManagement/servers/%s/caslibs/%s/tables", serverID, caslibName),
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: &resp,
	})
	return resp, err
}

// GetCASTableInfo returns metadata for a CAS table.
func (c *Client) GetCASTableInfo(ctx context.Context, serverID string, caslibName string, tableName string) (resp CASTable, err error) {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("caslibName", caslibName); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("tableName", tableName); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetCASTableInfo", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/casManagement/servers/%s/caslibs/%s/tables/%s", serverID, caslibName, tableName),
		accept: AcceptJSONError,
		result: &resp,
	})
	return resp, err
}

// GetCASTableColumns returns column metadata for a CAS table.
func (c *Client) GetCASTableColumns(ctx context.Context, serverID string, caslibName string, tableName string, opts ListOptions) (resp CASTableColumnsResponse, err error) {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("caslibName", caslibName); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("tableName", tableName); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetCASTableColumns", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/casManagement/servers/%s/caslibs/%s/tables/%s/columns", serverID, caslibName, tableName),
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: &resp,
	})
	return resp, err
}

// GetCASTableRows returns sample rows from a CAS table using dataTables and rowSets.
func (c *Client) GetCASTableRows(ctx context.Context, serverID string, caslibName string, tableName string, opts ListOptions) (resp CASTableRowsResponse, err error) {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("caslibName", caslibName); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("tableName", tableName); err != nil {
		return resp, err
	}

	if opts.Limit <= 0 {
		opts.Limit = 100
	}

	columns, err := c.getAllCASTableDataColumns(ctx, serverID, caslibName, tableName)
	if err != nil {
		return resp, err
	}

	var rowData casRowSetResponse
	_, err = c.do(ctx, "GetCASTableRows", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/rowSets/tables/%s/rows", casTableID(serverID, caslibName, tableName)),
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: &rowData,
	})
	if err != nil {
		return resp, err
	}

	columnNames := make([]string, 0, len(columns))
	for _, column := range columns {
		columnNames = append(columnNames, column.Name)
	}

	rows := make([]map[string]any, 0, len(rowData.Items))
	for _, item := range rowData.Items {
		row := make(map[string]any, len(item.Cells))
		for i, cell := range item.Cells {
			if i >= len(columnNames) {
				break
			}
			row[columnNames[i]] = cell
		}
		rows = append(rows, row)
	}

	return CASTableRowsResponse{
		Columns: columnNames,
		Rows:    rows,
		Count:   rowData.Count,
		Start:   opts.Start,
		Limit:   opts.Limit,
	}, nil
}

// GetCASTableDataColumns returns column metadata from the dataTables API.
func (c *Client) GetCASTableDataColumns(ctx context.Context, serverID string, caslibName string, tableName string, opts ListOptions) (resp CASTableColumnsResponse, err error) {
	if err := requireNonEmpty("serverID", serverID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("caslibName", caslibName); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("tableName", tableName); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetCASTableDataColumns", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/dataTables/dataSources/%s/tables/%s/columns", casDataSourceID(serverID, caslibName), tableName),
		accept: AcceptCollection,
		query:  listQuery(opts),
		result: &resp,
	})
	return resp, err
}

func (c *Client) getAllCASTableDataColumns(ctx context.Context, serverID string, caslibName string, tableName string) ([]CASTableColumn, error) {
	const pageLimit = 1000
	columns := make([]CASTableColumn, 0)
	for start := 0; ; start += pageLimit {
		page, err := c.GetCASTableDataColumns(ctx, serverID, caslibName, tableName, ListOptions{Start: start, Limit: pageLimit})
		if err != nil {
			return nil, err
		}
		columns = append(columns, page.Items...)
		if len(page.Items) < pageLimit || (page.Count > 0 && len(columns) >= page.Count) {
			return columns, nil
		}
	}
}

type casRowSetResponse struct {
	Count int `json:"count"`
	Items []struct {
		Cells []any `json:"cells"`
	} `json:"items"`
}

func casDataSourceID(serverID string, caslibName string) string {
	return fmt.Sprintf("cas~fs~%s~fs~%s", serverID, caslibName)
}

func casTableID(serverID string, caslibName string, tableName string) string {
	return fmt.Sprintf("%s~fs~%s", casDataSourceID(serverID, caslibName), tableName)
}
