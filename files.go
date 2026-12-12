package viya

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// FileListOptions configures SAS Viya Files Service collection paging and filtering.
type FileListOptions struct {
	Start      int
	Limit      int
	FilterName string
}

// ViyaFile describes a file stored in the SAS Viya Files Service.
type ViyaFile struct {
	ID                string    `json:"id"`
	Name              string    `json:"name"`
	ContentType       string    `json:"contentType,omitempty"`
	Size              int64     `json:"size,omitempty"`
	CreatedBy         string    `json:"createdBy,omitempty"`
	CreationTimeStamp time.Time `json:"creationTimeStamp,omitempty"`
	ModifiedBy        string    `json:"modifiedBy,omitempty"`
	ModifiedTimeStamp time.Time `json:"modifiedTimeStamp,omitempty"`
	Links             []Link    `json:"links,omitempty"`
	Version           int       `json:"version,omitempty"`
}

// ViyaFilesResponse is a collection of SAS Viya Files Service files.
type ViyaFilesResponse = ListResponse[ViyaFile]

// GetFiles returns files visible to the caller in the SAS Viya Files Service.
func (c *Client) GetFiles(ctx context.Context, opts FileListOptions) (resp ViyaFilesResponse, err error) {
	query := listQuery(ListOptions{Start: opts.Start, Limit: opts.Limit})
	if opts.FilterName != "" {
		query["filter"] = fmt.Sprintf("contains(name,'%s')", strings.ReplaceAll(opts.FilterName, "'", "''"))
	}

	_, err = c.do(ctx, "GetFiles", apiCall{
		method: http.MethodGet,
		path:   "/files/files",
		accept: AcceptCollection,
		query:  query,
		result: &resp,
	})
	return resp, err
}

// GetFileInfo returns metadata for one file in the SAS Viya Files Service.
func (c *Client) GetFileInfo(ctx context.Context, fileID string) (resp ViyaFile, err error) {
	if err := requireNonEmpty("fileID", fileID); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetFileInfo", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/files/files/%s", fileID),
		accept: AcceptJSONError,
		result: &resp,
	})
	return resp, err
}

// UploadFile uploads content to the SAS Viya Files Service.
func (c *Client) UploadFile(ctx context.Context, fileName string, contentType string, content []byte) (resp ViyaFile, err error) {
	return c.UploadFileFromReader(ctx, fileName, contentType, bytes.NewReader(content))
}

// UploadFileFromReader uploads content from r to the SAS Viya Files Service.
func (c *Client) UploadFileFromReader(ctx context.Context, fileName string, contentType string, r io.Reader) (resp ViyaFile, err error) {
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	_, err = c.do(ctx, "UploadFileFromReader", apiCall{
		method:      http.MethodPost,
		path:        "/files/files",
		accept:      AcceptJSONError,
		body:        r,
		contentType: contentType,
		headers: map[string]string{
			"Content-Disposition": fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(fileName, `"`, `\"`)),
		},
		result: &resp,
	})
	return resp, err
}

// DownloadFile downloads content from the SAS Viya Files Service.
func (c *Client) DownloadFile(ctx context.Context, fileID string) (content []byte, err error) {
	if err := requireNonEmpty("fileID", fileID); err != nil {
		return nil, err
	}

	resp, err := c.do(ctx, "DownloadFile", apiCall{
		method:  http.MethodGet,
		path:    c.apiPath("/files/files/%s/content", fileID),
		accept:  AcceptOctetError,
		rawBody: true,
	})
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()
	content, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read file content: %w", err)
	}

	return content, nil
}

// OpenFile returns a streaming reader for a SAS Viya Files Service file.
// The caller must close the returned reader.
func (c *Client) OpenFile(ctx context.Context, fileID string) (io.ReadCloser, error) {
	if err := requireNonEmpty("fileID", fileID); err != nil {
		return nil, err
	}

	resp, err := c.do(ctx, "OpenFile", apiCall{
		method:  http.MethodGet,
		path:    c.apiPath("/files/files/%s/content", fileID),
		accept:  AcceptOctetError,
		rawBody: true,
	})
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// DownloadFileTo streams a SAS Viya Files Service file into w.
func (c *Client) DownloadFileTo(ctx context.Context, fileID string, w io.Writer) error {
	reader, err := c.OpenFile(ctx, fileID)
	if err != nil {
		return err
	}
	defer reader.Close()

	if _, err := io.Copy(w, reader); err != nil {
		return fmt.Errorf("failed to copy file content: %w", err)
	}
	return nil
}
