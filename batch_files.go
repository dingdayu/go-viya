package viya

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// BatchFile describes a file stored in a SAS Viya Batch file set.
type BatchFile struct {
	CreationTimeStamp time.Time `json:"creationTimeStamp"`
	CreatedBy         string    `json:"createdBy"`
	ModifiedTimeStamp time.Time `json:"modifiedTimeStamp"`
	ModifiedBy        string    `json:"modifiedBy"`
	FileSetID         string    `json:"fileSetId"`
	Name              string    `json:"name"`
	Size              int64     `json:"size"`
	Links             []Link    `json:"links"`
	Version           int       `json:"version"`
}

// BatchFilesResponse is a collection of SAS Viya Batch files.
type BatchFilesResponse = ListResponse[BatchFile]

// GetBatchFiles returns files in a SAS Viya Batch file set.
func (c *Client) GetBatchFiles(ctx context.Context, fileSetId string, opts ...ListOptions) (resp BatchFilesResponse, err error) {
	if err := requireNonEmpty("fileSetId", fileSetId); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetBatchFileSetFiles", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/batch/fileSets/%s/files", fileSetId),
		accept: AcceptCollection,
		query:  listQuery(firstListOptions(opts)),
		result: &resp,
	})
	return resp, err
}

// GetBatchFileInfo returns metadata for one file in a SAS Viya Batch file set.
func (c *Client) GetBatchFileInfo(ctx context.Context, fileSetId string, fileName string) (resp BatchFile, err error) {
	if err := requireNonEmpty("fileSetId", fileSetId); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("fileName", fileName); err != nil {
		return resp, err
	}

	_, err = c.do(ctx, "GetBatchFileInfo", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/batch/fileSets/%s/files/%s", fileSetId, fileName),
		accept: AcceptBatchFile,
		result: &resp,
	})
	return resp, err
}

// DownloadBatchFile downloads a file from a SAS Viya Batch file set.
func (c *Client) DownloadBatchFile(ctx context.Context, fileSetId string, fileName string) (content []byte, err error) {
	if err := requireNonEmpty("fileSetId", fileSetId); err != nil {
		return nil, err
	}
	if err := requireNonEmpty("fileName", fileName); err != nil {
		return nil, err
	}

	resp, err := c.do(ctx, "DownloadBatchFile", apiCall{
		method:  http.MethodGet,
		path:    c.apiPath("/batch/fileSets/%s/files/%s", fileSetId, fileName),
		accept:  AcceptOctetError,
		rawBody: true,
	})
	if err != nil {
		return nil, err
	}

	defer resp.Body.Close()
	content, err = io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read batch file content: %w", err)
	}

	return content, nil
}

// OpenBatchFile returns a streaming reader for a file in a SAS Viya Batch file
// set. The caller must close the returned reader.
func (c *Client) OpenBatchFile(ctx context.Context, fileSetId string, fileName string) (io.ReadCloser, error) {
	if err := requireNonEmpty("fileSetId", fileSetId); err != nil {
		return nil, err
	}
	if err := requireNonEmpty("fileName", fileName); err != nil {
		return nil, err
	}

	resp, err := c.do(ctx, "OpenBatchFile", apiCall{
		method:  http.MethodGet,
		path:    c.apiPath("/batch/fileSets/%s/files/%s", fileSetId, fileName),
		accept:  AcceptOctetError,
		rawBody: true,
	})
	if err != nil {
		return nil, err
	}
	return resp.Body, nil
}

// DownloadBatchFileTo streams a file from a SAS Viya Batch file set into w.
func (c *Client) DownloadBatchFileTo(ctx context.Context, fileSetId string, fileName string, w io.Writer) error {
	reader, err := c.OpenBatchFile(ctx, fileSetId, fileName)
	if err != nil {
		return err
	}
	defer reader.Close()

	if _, err := io.Copy(w, reader); err != nil {
		return fmt.Errorf("failed to copy batch file content: %w", err)
	}
	return nil
}

// UploadBatchFile uploads or replaces a file in a SAS Viya Batch file set.
func (c *Client) UploadBatchFile(ctx context.Context, fileSetId string, fileName string, content []byte) (err error) {
	return c.UploadBatchFileFromReader(ctx, fileSetId, fileName, bytes.NewReader(content))
}

// UploadBatchFileFromReader uploads or replaces a file in a SAS Viya Batch file set
// from content read from r.
func (c *Client) UploadBatchFileFromReader(ctx context.Context, fileSetId string, fileName string, r io.Reader) (err error) {
	if err := requireNonEmpty("fileSetId", fileSetId); err != nil {
		return err
	}
	if err := requireNonEmpty("fileName", fileName); err != nil {
		return err
	}

	_, err = c.do(ctx, "UploadBatchFileFromReader", apiCall{
		method:      http.MethodPut,
		path:        c.apiPath("/batch/fileSets/%s/files/%s", fileSetId, fileName),
		accept:      AcceptErrorOnly,
		body:        r,
		contentType: "application/octet-stream",
	})
	return err
}
