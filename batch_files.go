package viya

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/dingdayu/go-viya/internal/rest"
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

// DownloadBatchFile downloads a full file from a SAS Viya Batch file set.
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
	if err := requireFullBatchFile(resp, fileName); err != nil {
		return nil, err
	}
	content, err = io.ReadAll(resp.Body)
	if err != nil {
		if errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("%w: failed to read batch file content: %w", ErrContentTruncated, err)
		}
		return nil, fmt.Errorf("failed to read batch file content: %w", err)
	}

	return content, nil
}

// BatchFileDownload describes one streamed Batch file download.
type BatchFileDownload struct {
	ContentType   string
	ContentLength int64
	BytesWritten  int64
	ETag          string
	ContentRange  string
	StatusCode    int
	Complete      bool
	Integrity     ContentIntegrity
}

// DownloadBatchFileToLimited streams a file into w with a local byte bound.
// It rejects partial responses before writing and verifies Content-Length when
// the provider supplies one, so a truncated body is not mistaken for a complete file.
func (c *Client) DownloadBatchFileToLimited(ctx context.Context, fileSetId string, fileName string, w io.Writer, maxBytes int64) (result BatchFileDownload, err error) {
	if err := requireNonEmpty("fileSetId", fileSetId); err != nil {
		return result, err
	}
	if err := requireNonEmpty("fileName", fileName); err != nil {
		return result, err
	}
	resp, err := c.do(ctx, "DownloadBatchFileToLimited", apiCall{
		method:  http.MethodGet,
		path:    c.apiPath("/batch/fileSets/%s/files/%s", fileSetId, fileName),
		accept:  AcceptOctetError,
		rawBody: true,
	})
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	result.StatusCode = resp.StatusCode()
	result.ETag = resp.Header().Get("ETag")
	result.ContentRange = resp.Header().Get("Content-Range")
	result.Integrity = ContentPartial
	if err := requireFullBatchFile(resp, fileName); err != nil {
		return result, err
	}
	result.ContentType = resp.Header().Get("Content-Type")
	result.ContentLength = parseContentLength(resp.Header().Get("Content-Length"))
	if isHTMLMediaType(result.ContentType) {
		return result, fmt.Errorf("%w: batch file %q returned an HTML response instead of file content", ErrUnexpectedContent, fileName)
	}
	if maxBytes > 0 {
		w = &limitedWriter{writer: w, remaining: maxBytes}
	}
	result.BytesWritten, err = io.Copy(w, resp.Body)
	if err != nil {
		switch {
		case maxBytes > 0 && result.BytesWritten >= maxBytes:
			return result, fmt.Errorf("%w: batch file %q exceeds the %d byte local limit", ErrContentTooLarge, fileName, maxBytes)
		case errors.Is(err, io.ErrUnexpectedEOF):
			return result, fmt.Errorf("%w: batch file %q: %w", ErrContentTruncated, fileName, err)
		default:
			return result, fmt.Errorf("failed to copy batch file content: %w", err)
		}
	}
	if maxBytes > 0 && result.BytesWritten > maxBytes {
		return result, fmt.Errorf("%w: batch file %q exceeds the %d byte local limit", ErrContentTooLarge, fileName, maxBytes)
	}
	if result.ContentLength >= 0 && result.BytesWritten != result.ContentLength {
		return result, fmt.Errorf("%w: batch file %q received %d of %d bytes", ErrContentTruncated, fileName, result.BytesWritten, result.ContentLength)
	}
	result.Complete = true
	result.Integrity = ContentComplete
	return result, nil
}

func requireFullBatchFile(resp *rest.Response, fileName string) error {
	// These requests never ask for a byte range. An unsolicited Content-Range
	// cannot prove completeness, even if the body matches its Content-Length.
	if resp.StatusCode() == http.StatusPartialContent || len(resp.Header().Values("Content-Range")) != 0 {
		return fmt.Errorf("%w: batch file %q returned partial content (HTTP %d)", ErrUnexpectedPartialContent, fileName, resp.StatusCode())
	}
	return nil
}

type limitedWriter struct {
	writer    io.Writer
	remaining int64
}

func (w *limitedWriter) Write(p []byte) (int, error) {
	if w.remaining <= 0 {
		return 0, fmt.Errorf("local byte limit reached")
	}
	if int64(len(p)) > w.remaining {
		n, err := w.writer.Write(p[:w.remaining])
		w.remaining -= int64(n)
		if err != nil {
			return n, err
		}
		return n, fmt.Errorf("local byte limit reached")
	}
	n, err := w.writer.Write(p)
	w.remaining -= int64(n)
	return n, err
}

// OpenBatchFile returns a streaming reader for a full file in a SAS Viya Batch
// file set. The caller must close the returned reader.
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
	if err := requireFullBatchFile(resp, fileName); err != nil {
		resp.Body.Close()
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
