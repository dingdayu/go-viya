package viya

import (
	"context"
	"io"
	"time"
)

// ComputeService groups Compute API operations. It delegates to the flat
// Client methods and adds no behavior of its own.
type ComputeService struct {
	c *Client

	Contexts *ComputeContextsService
	Sessions *ComputeSessionsService
	Jobs     *ComputeJobsService
	Files    *ComputeFilesService
}

func newComputeService(client *Client) *ComputeService {
	service := &ComputeService{c: client}
	service.Contexts = &ComputeContextsService{c: client}
	service.Sessions = &ComputeSessionsService{c: client}
	service.Jobs = &ComputeJobsService{c: client}
	service.Files = &ComputeFilesService{c: client}
	return service
}

// ComputeContextsService groups Compute context operations.
type ComputeContextsService struct {
	c *Client
}

// List returns Compute contexts.
func (s *ComputeContextsService) List(ctx context.Context, opts ...ListOptions) (ComputeContextsResponse, error) {
	return s.c.GetComputeContexts(ctx, opts...)
}

// Get returns one Compute context.
func (s *ComputeContextsService) Get(ctx context.Context, contextID string) (ComputeContext, error) {
	return s.c.GetComputeContextInfo(ctx, contextID)
}

// ComputeSessionsService groups Compute session operations.
type ComputeSessionsService struct {
	c *Client
}

// Create creates a Compute session from a context.
func (s *ComputeSessionsService) Create(ctx context.Context, contextID string, req CreateComputeSessionRequest) (ComputeSession, error) {
	return s.c.CreateComputeSession(ctx, contextID, req)
}

// List returns active Compute sessions.
func (s *ComputeSessionsService) List(ctx context.Context, opts ...ListOptions) (ComputeSessionsResponse, error) {
	return s.c.GetComputeSessionsList(ctx, opts...)
}

// Get returns one Compute session.
func (s *ComputeSessionsService) Get(ctx context.Context, sessionID string) (ComputeSession, error) {
	return s.c.GetComputeSessionInfo(ctx, sessionID)
}

// Delete deletes a Compute session.
func (s *ComputeSessionsService) Delete(ctx context.Context, sessionID string) error {
	return s.c.DeleteComputeSession(ctx, sessionID)
}

// State returns the plain-text state of a Compute session.
func (s *ComputeSessionsService) State(ctx context.Context, sessionID string) (string, error) {
	return s.c.GetComputeSessionState(ctx, sessionID)
}

// SetState updates a Compute session state, optionally with WithIfMatch.
func (s *ComputeSessionsService) SetState(ctx context.Context, sessionID string, state string, opts ...RequestOption) (string, error) {
	return s.c.SetComputeSessionState(ctx, sessionID, state, opts...)
}

// Cancel requests cancellation of running work in a Compute session.
func (s *ComputeSessionsService) Cancel(ctx context.Context, sessionID string, opts ...RequestOption) (string, error) {
	return s.c.CancelComputeSession(ctx, sessionID, opts...)
}

// ComputeJobsService groups Compute job operations.
type ComputeJobsService struct {
	c *Client
}

// Create submits SAS code to a Compute session.
func (s *ComputeJobsService) Create(ctx context.Context, sessionID string, req CreateComputeJobRequest) (ComputeJob, error) {
	return s.c.CreateComputeJob(ctx, sessionID, req)
}

// CreateWithReceipt submits SAS code to a Compute session and returns a typed receipt.
func (s *ComputeJobsService) CreateWithReceipt(ctx context.Context, sessionID string, req CreateComputeJobRequest) (ComputeJobReceipt, error) {
	return s.c.CreateComputeJobWithReceipt(ctx, sessionID, req)
}

// List returns jobs in a Compute session.
func (s *ComputeJobsService) List(ctx context.Context, sessionID string) (ComputeJobsResponse, error) {
	return s.c.GetComputeJobsList(ctx, sessionID)
}

// Get returns one Compute job.
func (s *ComputeJobsService) Get(ctx context.Context, sessionID string, jobID string) (ComputeJob, error) {
	return s.c.GetComputeJobInfo(ctx, sessionID, jobID)
}

// Delete deletes a Compute job.
func (s *ComputeJobsService) Delete(ctx context.Context, sessionID string, jobID string) error {
	return s.c.DeleteComputeJob(ctx, sessionID, jobID)
}

// State returns the plain-text state of a Compute job.
func (s *ComputeJobsService) State(ctx context.Context, sessionID string, jobID string) (string, error) {
	return s.c.GetComputeJobState(ctx, sessionID, jobID)
}

// SetState updates a Compute job state, optionally with WithIfMatch.
func (s *ComputeJobsService) SetState(ctx context.Context, sessionID string, jobID string, state string, opts ...RequestOption) (string, error) {
	return s.c.SetComputeJobState(ctx, sessionID, jobID, state, opts...)
}

// Cancel requests cancellation of a Compute job.
func (s *ComputeJobsService) Cancel(ctx context.Context, sessionID string, jobID string, opts ...RequestOption) (string, error) {
	return s.c.CancelComputeJob(ctx, sessionID, jobID, opts...)
}

// Wait polls a Compute job until it reaches a terminal state.
func (s *ComputeJobsService) Wait(ctx context.Context, sessionID string, jobID string, interval time.Duration) (ComputeJob, error) {
	return s.c.WaitComputeJobCompleted(ctx, sessionID, jobID, interval)
}

// Log returns Compute job log lines.
func (s *ComputeJobsService) Log(ctx context.Context, sessionID string, jobID string) (ComputeLogLinesResponse, error) {
	return s.c.GetComputeJobLog(ctx, sessionID, jobID)
}

// LogText returns the Compute job log as plain text.
func (s *ComputeJobsService) LogText(ctx context.Context, sessionID string, jobID string) (string, error) {
	return s.c.GetComputeJobLogText(ctx, sessionID, jobID)
}

// Listing returns Compute job listing lines.
func (s *ComputeJobsService) Listing(ctx context.Context, sessionID string, jobID string) (ComputeLogLinesResponse, error) {
	return s.c.GetComputeJobListing(ctx, sessionID, jobID)
}

// ListingText returns the Compute job listing as plain text.
func (s *ComputeJobsService) ListingText(ctx context.Context, sessionID string, jobID string) (string, error) {
	return s.c.GetComputeJobListingText(ctx, sessionID, jobID)
}

// ComputeFilesService groups read-only Compute session file and fileref operations.
type ComputeFilesService struct {
	c *Client
}

// Properties returns properties for a file or directory in a session.
func (s *ComputeFilesService) Properties(ctx context.Context, sessionID string, filePath string, opts ...ComputeFilePropertiesOptions) (ComputeFileProperties, error) {
	return s.c.GetComputeFileProperties(ctx, sessionID, filePath, opts...)
}

// Fileref returns metadata for an existing fileref without assigning one.
func (s *ComputeFilesService) Fileref(ctx context.Context, sessionID string, fileref string) (ComputeFileref, error) {
	return s.c.GetComputeFilerefInfo(ctx, sessionID, fileref)
}

// FileContent reads a session file with a local byte limit.
func (s *ComputeFilesService) FileContent(ctx context.Context, sessionID string, filePath string, maxBytes int64) (ComputeFileContent, error) {
	return s.c.GetComputeFileContentBounded(ctx, sessionID, filePath, maxBytes)
}

// FilerefContent reads an existing fileref with a local byte limit.
func (s *ComputeFilesService) FilerefContent(ctx context.Context, sessionID string, fileref string, maxBytes int64) (ComputeFileContent, error) {
	return s.c.GetComputeFilerefContentBounded(ctx, sessionID, fileref, maxBytes)
}

// DownloadFileToLimited streams a session file with a local byte limit.
func (s *ComputeFilesService) DownloadFileToLimited(ctx context.Context, sessionID string, filePath string, w io.Writer, maxBytes int64) (ComputeFileDownload, error) {
	return s.c.DownloadComputeFileToLimited(ctx, sessionID, filePath, w, maxBytes)
}

// DownloadFilerefToLimited streams an existing fileref with a local byte limit.
func (s *ComputeFilesService) DownloadFilerefToLimited(ctx context.Context, sessionID string, fileref string, w io.Writer, maxBytes int64) (ComputeFileDownload, error) {
	return s.c.DownloadComputeFilerefToLimited(ctx, sessionID, fileref, w, maxBytes)
}
