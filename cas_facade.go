package viya

import (
	"context"
	"io"
)

// CASService groups CAS Management API operations.
type CASService struct {
	c *Client

	Servers *CASServersService
	Libs    *CASLibsService
	Tables  *CASTablesService
}

func newCASService(client *Client) *CASService {
	service := &CASService{c: client}
	service.Servers = &CASServersService{c: client}
	service.Libs = &CASLibsService{c: client}
	service.Tables = &CASTablesService{c: client}
	return service
}

// CASServersService groups CAS server operations.
type CASServersService struct {
	c *Client
}

// List returns CAS servers.
func (s *CASServersService) List(ctx context.Context, opts ListOptions) (CASServersResponse, error) {
	return s.c.GetCASServers(ctx, opts)
}

// CASLibsService groups CAS library operations.
type CASLibsService struct {
	c *Client
}

// List returns caslibs for a CAS server.
func (s *CASLibsService) List(ctx context.Context, serverID string, opts ListOptions) (CASLibsResponse, error) {
	return s.c.GetCASLibs(ctx, serverID, opts)
}

// Get returns one caslib.
func (s *CASLibsService) Get(ctx context.Context, serverID string, caslibName string) (CASLib, error) {
	return s.c.GetCASLibInfo(ctx, serverID, caslibName)
}

// CASTablesService groups CAS table operations.
type CASTablesService struct {
	c *Client
}

// List returns tables in a caslib.
func (s *CASTablesService) List(ctx context.Context, serverID string, caslibName string, opts ListOptions) (CASTablesResponse, error) {
	return s.c.GetCASTables(ctx, serverID, caslibName, opts)
}

// Get returns metadata for one table.
func (s *CASTablesService) Get(ctx context.Context, serverID string, caslibName string, tableName string) (CASTable, error) {
	return s.c.GetCASTableInfo(ctx, serverID, caslibName, tableName)
}

// Columns returns table column metadata.
func (s *CASTablesService) Columns(ctx context.Context, serverID string, caslibName string, tableName string, opts ListOptions) (CASTableColumnsResponse, error) {
	return s.c.GetCASTableColumns(ctx, serverID, caslibName, tableName, opts)
}

// Rows returns sample rows from a table.
func (s *CASTablesService) Rows(ctx context.Context, serverID string, caslibName string, tableName string, opts ListOptions) (CASTableRowsResponse, error) {
	return s.c.GetCASTableRows(ctx, serverID, caslibName, tableName, opts)
}

// Load loads a table into CAS memory.
func (s *CASTablesService) Load(ctx context.Context, serverID string, caslibName string, tableName string, replace bool, scope string) error {
	return s.c.LoadCASTableToMemory(ctx, serverID, caslibName, tableName, replace, scope)
}

// Unload unloads a table from CAS memory.
func (s *CASTablesService) Unload(ctx context.Context, serverID string, caslibName string, tableName string) error {
	return s.c.UnloadCASTableFromMemory(ctx, serverID, caslibName, tableName)
}

// Promote promotes a table to global scope.
func (s *CASTablesService) Promote(ctx context.Context, serverID string, caslibName string, tableName string) (CASTable, error) {
	return s.c.PromoteCASTable(ctx, serverID, caslibName, tableName)
}

// UploadCSV uploads CSV bytes into a CAS table.
func (s *CASTablesService) UploadCSV(ctx context.Context, serverID string, caslibName string, tableName string, csv []byte) (CASTable, error) {
	return s.c.UploadCSVToCASTable(ctx, serverID, caslibName, tableName, csv)
}

// UploadCSVFromReader uploads CSV from r into a CAS table.
func (s *CASTablesService) UploadCSVFromReader(ctx context.Context, serverID string, caslibName string, tableName string, r io.Reader) (CASTable, error) {
	return s.c.UploadCSVToCASTableFromReader(ctx, serverID, caslibName, tableName, r)
}
