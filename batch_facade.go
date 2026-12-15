package viya

import (
	"context"
	"io"
	"time"
)

// BatchService groups Batch API operations. It delegates to the flat Client
// methods and adds no behavior of its own.
type BatchService struct {
	c *Client

	Contexts *BatchContextsService
	Jobs     *BatchJobsService
	FileSets *BatchFileSetsService
	Files    *BatchFilesService
	Servers  *BatchServersService
}

func newBatchService(client *Client) *BatchService {
	service := &BatchService{c: client}
	service.Contexts = &BatchContextsService{c: client}
	service.Jobs = &BatchJobsService{c: client}
	service.FileSets = &BatchFileSetsService{c: client}
	service.Files = &BatchFilesService{c: client}
	service.Servers = &BatchServersService{c: client}
	return service
}

// BatchContextsService groups Batch context operations.
type BatchContextsService struct {
	c *Client
}

// List returns Batch contexts.
func (s *BatchContextsService) List(ctx context.Context, opts ...ListOptions) (BatchContextsResponse, error) {
	return s.c.GetBatchContexts(ctx, opts...)
}

// GetByName returns the Batch context with the given name.
func (s *BatchContextsService) GetByName(ctx context.Context, name string) (BatchContext, error) {
	return s.c.GetBatchContextByName(ctx, name)
}

// BatchJobsService groups Batch job operations.
type BatchJobsService struct {
	c *Client
}

// List returns Batch jobs.
func (s *BatchJobsService) List(ctx context.Context, opts ...ListOptions) (BatchJobsResponse, error) {
	return s.c.GetBatchJobsList(ctx, opts...)
}

// Get returns one Batch job.
func (s *BatchJobsService) Get(ctx context.Context, jobID string) (BatchJob, error) {
	return s.c.GetBatchJobInfo(ctx, jobID)
}

// Create submits a Batch job.
func (s *BatchJobsService) Create(ctx context.Context, req SubmitBatchJobRequest) (BatchJob, error) {
	return s.c.CreateBatchJob(ctx, req)
}

// CreateVersioned submits a Batch job with an explicit versioned request media type.
func (s *BatchJobsService) CreateVersioned(ctx context.Context, req SubmitBatchJobRequest) (BatchJob, error) {
	return s.c.CreateBatchJobVersioned(ctx, req)
}

// CreateWithReceipt submits a Batch job and returns a typed receipt.
func (s *BatchJobsService) CreateWithReceipt(ctx context.Context, req SubmitBatchJobRequest) (BatchJobReceipt, error) {
	return s.c.CreateBatchJobWithReceipt(ctx, req)
}

// Delete deletes a Batch job.
func (s *BatchJobsService) Delete(ctx context.Context, jobID string) error {
	return s.c.DeleteBatchJob(ctx, jobID)
}

// Cancel requests cancellation of a Batch job.
func (s *BatchJobsService) Cancel(ctx context.Context, jobID string) error {
	return s.c.CancelBatchJob(ctx, jobID)
}

// SendInput sends STDIN lines to a running Batch job.
func (s *BatchJobsService) SendInput(ctx context.Context, jobID string, input []string) error {
	return s.c.SendBatchJobInput(ctx, jobID, input)
}

// Output returns STDOUT and STDERR text from a running Batch job.
func (s *BatchJobsService) Output(ctx context.Context, jobID string) (BatchJobOutput, error) {
	return s.c.GetBatchJobOutput(ctx, jobID)
}

// State returns the plain-text state of a Batch job.
func (s *BatchJobsService) State(ctx context.Context, jobID string) (string, error) {
	return s.c.GetBatchJobState(ctx, jobID)
}

// Wait polls a Batch job until it completes or fails.
func (s *BatchJobsService) Wait(ctx context.Context, jobID string, interval time.Duration) (BatchJob, error) {
	return s.c.WaitBatchJobCompleted(ctx, jobID, interval)
}

// BatchFileSetsService groups Batch file set operations.
type BatchFileSetsService struct {
	c *Client
}

// List returns Batch file sets.
func (s *BatchFileSetsService) List(ctx context.Context, opts ...ListOptions) (BatchFileSetsResponse, error) {
	return s.c.GetBatchFileSetsList(ctx, opts...)
}

// Get returns one Batch file set.
func (s *BatchFileSetsService) Get(ctx context.Context, fileSetID string) (BatchFileSet, error) {
	return s.c.GetBatchFileSetsInfo(ctx, fileSetID)
}

// Create creates a Batch file set.
func (s *BatchFileSetsService) Create(ctx context.Context, contextID string) (BatchFileSet, error) {
	return s.c.CreateBatchFileSet(ctx, contextID)
}

// Delete deletes a Batch file set.
func (s *BatchFileSetsService) Delete(ctx context.Context, fileSetID string) error {
	return s.c.DeleteBatchFileSet(ctx, fileSetID)
}

// BatchFilesService groups Batch file operations.
type BatchFilesService struct {
	c *Client
}

// List returns files in a Batch file set.
func (s *BatchFilesService) List(ctx context.Context, fileSetID string, opts ...ListOptions) (BatchFilesResponse, error) {
	return s.c.GetBatchFiles(ctx, fileSetID, opts...)
}

// Get returns metadata for one Batch file.
func (s *BatchFilesService) Get(ctx context.Context, fileSetID string, fileName string) (BatchFile, error) {
	return s.c.GetBatchFileInfo(ctx, fileSetID, fileName)
}

// Download returns a Batch file as bytes.
func (s *BatchFilesService) Download(ctx context.Context, fileSetID string, fileName string) ([]byte, error) {
	return s.c.DownloadBatchFile(ctx, fileSetID, fileName)
}

// DownloadTo streams a Batch file into w.
func (s *BatchFilesService) DownloadTo(ctx context.Context, fileSetID string, fileName string, w io.Writer) error {
	return s.c.DownloadBatchFileTo(ctx, fileSetID, fileName, w)
}

// Open returns a streaming reader for a Batch file.
func (s *BatchFilesService) Open(ctx context.Context, fileSetID string, fileName string) (io.ReadCloser, error) {
	return s.c.OpenBatchFile(ctx, fileSetID, fileName)
}

// Upload uploads or replaces a Batch file.
func (s *BatchFilesService) Upload(ctx context.Context, fileSetID string, fileName string, content []byte) error {
	return s.c.UploadBatchFile(ctx, fileSetID, fileName, content)
}

// UploadFromReader uploads or replaces a Batch file from r.
func (s *BatchFilesService) UploadFromReader(ctx context.Context, fileSetID string, fileName string, r io.Reader) error {
	return s.c.UploadBatchFileFromReader(ctx, fileSetID, fileName, r)
}

// BatchServersService groups reusable Batch server operations.
type BatchServersService struct {
	c *Client
}

// List returns reusable Batch servers.
func (s *BatchServersService) List(ctx context.Context, opts ...ListOptions) (BatchServersResponse, error) {
	return s.c.GetBatchServersList(ctx, opts...)
}

// Get returns one reusable Batch server.
func (s *BatchServersService) Get(ctx context.Context, serverID string) (BatchServer, error) {
	return s.c.GetBatchServerInfo(ctx, serverID)
}

// Delete deletes a reusable Batch server.
func (s *BatchServersService) Delete(ctx context.Context, serverID string) error {
	return s.c.DeleteBatchServer(ctx, serverID)
}
