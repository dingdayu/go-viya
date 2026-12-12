package viya

import (
	"context"
	"io"
)

// FilesService groups SAS Viya Files Service operations.
type FilesService struct {
	c *Client
}

// List returns files visible to the caller.
func (s *FilesService) List(ctx context.Context, opts FileListOptions) (ViyaFilesResponse, error) {
	return s.c.GetFiles(ctx, opts)
}

// Get returns metadata for one file.
func (s *FilesService) Get(ctx context.Context, fileID string) (ViyaFile, error) {
	return s.c.GetFileInfo(ctx, fileID)
}

// Upload uploads content to the Files Service.
func (s *FilesService) Upload(ctx context.Context, fileName string, contentType string, content []byte) (ViyaFile, error) {
	return s.c.UploadFile(ctx, fileName, contentType, content)
}

// UploadFromReader uploads content from r to the Files Service.
func (s *FilesService) UploadFromReader(ctx context.Context, fileName string, contentType string, r io.Reader) (ViyaFile, error) {
	return s.c.UploadFileFromReader(ctx, fileName, contentType, r)
}

// Download returns a file as bytes.
func (s *FilesService) Download(ctx context.Context, fileID string) ([]byte, error) {
	return s.c.DownloadFile(ctx, fileID)
}

// DownloadTo streams a file into w.
func (s *FilesService) DownloadTo(ctx context.Context, fileID string, w io.Writer) error {
	return s.c.DownloadFileTo(ctx, fileID, w)
}

// Open returns a streaming reader for a file.
func (s *FilesService) Open(ctx context.Context, fileID string) (io.ReadCloser, error) {
	return s.c.OpenFile(ctx, fileID)
}
