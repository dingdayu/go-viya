package viya

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

// Compute API file content documentation:
// https://developer.sas.com/rest-apis/compute-v22/getFileContentFromSystem

// ComputeFileProperties describes a file or directory exposed by a Compute
// session filesystem endpoint. Paths are session filesystem paths, not host
// paths on the machine running this client. Deployments differ in how Path and
// Name are populated: Path may be the complete file path, or it may be the
// parent directory while Name is the single file name (expandPath does not
// change that representation). Both raw fields are preserved as returned.
type ComputeFileProperties struct {
	Version           int       `json:"version"`
	IsDirectory       bool      `json:"isDirectory"`
	ReadOnly          bool      `json:"readOnly"`
	Links             []Link    `json:"links"`
	Name              string    `json:"name"`
	Path              string    `json:"path"`
	Size              int64     `json:"size"`
	ModifiedTimeStamp time.Time `json:"modifiedTimeStamp"`
	CreationTimeStamp time.Time `json:"creationTimeStamp"`
	ETag              string    `json:"-"`
}

// ComputeFileref describes an existing SAS fileref in a Compute session.
// Reading a fileref does not assign or create one; assignment is a separate
// mutating operation and is not wrapped by this read-only helper.
type ComputeFileref struct {
	Version           int       `json:"version"`
	AccessMethod      string    `json:"accessMethod"`
	IsDirectory       bool      `json:"isDirectory"`
	Links             []Link    `json:"links"`
	Name              string    `json:"name"`
	ModifiedTimeStamp time.Time `json:"modifiedTimeStamp"`
	FileName          string    `json:"fileName"`
	FileSize          int64     `json:"fileSize"`
	ID                string    `json:"id"`
	FilePath          string    `json:"filePath"`
}

// ComputeFilePropertiesOptions configures read-only file property queries.
type ComputeFilePropertiesOptions struct {
	// ExpandPath asks the server to return fully qualified paths in links.
	ExpandPath bool
}

// ComputeFileContent is one bounded file content read from a Compute session.
// ContentInfo reports the media type, advertised length, bytes read, and
// completeness of the response.
type ComputeFileContent struct {
	Content []byte
	ContentInfo
}

// GetComputeFileProperties returns properties for a file or directory in a
// Compute session. filePath is a session filesystem path; forward slashes are
// encoded as ~fs~ per the Compute API contract before URL escaping.
//
// This method is verified against the documented Compute v22/v24 contract and
// local HTTP contract tests. It does not require or guarantee a client-side
// mount; deployment lockdown and session filesystem permissions still apply.
func (c *Client) GetComputeFileProperties(ctx context.Context, sessionID string, filePath string, opts ...ComputeFilePropertiesOptions) (resp ComputeFileProperties, err error) {
	if err := requireNonEmpty("sessionID", sessionID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("filePath", filePath); err != nil {
		return resp, err
	}

	query := map[string]string(nil)
	if len(opts) > 0 && opts[0].ExpandPath {
		query = map[string]string{"expandPath": "true"}
	}
	httpResp, err := c.do(ctx, "GetComputeFileProperties", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/sessions/%s/files/%s", sessionID, computeFileSystemPath(filePath)),
		accept: AcceptComputeFileProperties,
		query:  query,
		result: &resp,
	})
	if err != nil {
		return resp, err
	}
	resp.ETag = httpResp.Header().Get("ETag")
	return resp, nil
}

// GetComputeFilerefInfo returns metadata for an existing fileref in a Compute
// session. The fileref name must be eight characters or fewer per the Compute
// API contract. This is a read-only lookup; it does not assign a fileref.
func (c *Client) GetComputeFilerefInfo(ctx context.Context, sessionID string, fileref string) (resp ComputeFileref, err error) {
	if err := requireNonEmpty("fileref", fileref); err != nil {
		return resp, err
	}
	if utf8.RuneCountInString(fileref) > 8 {
		return resp, &InvalidParameterError{Parameter: "fileref", Reason: "must not exceed 8 characters"}
	}

	_, err = c.do(ctx, "GetComputeFilerefInfo", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/compute/sessions/%s/filerefs/%s", sessionID, fileref),
		accept: AcceptComputeFileref,
		result: &resp,
	})
	return resp, err
}

// GetComputeFileContentBounded reads a file from a Compute session filesystem
// path with a local byte limit. It preserves Content-Type, Content-Length,
// Content-Range, ETag, bytes read, and completeness, and rejects unsolicited
// partial responses and truncated bodies. Redirects are not followed.
func (c *Client) GetComputeFileContentBounded(ctx context.Context, sessionID string, filePath string, maxBytes int64) (resp ComputeFileContent, err error) {
	if err := requireNonEmpty("sessionID", sessionID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("filePath", filePath); err != nil {
		return resp, err
	}
	if maxBytes <= 0 {
		return resp, &InvalidParameterError{Parameter: "maxBytes", Reason: "must be greater than zero"}
	}

	httpResp, err := c.do(ctx, "GetComputeFileContentBounded", apiCall{
		method:     http.MethodGet,
		path:       c.apiPath("/compute/sessions/%s/files/%s/content", sessionID, computeFileSystemPath(filePath)),
		accept:     AcceptAnyError,
		rawBody:    true,
		noRedirect: true,
	})
	if err != nil {
		return resp, err
	}
	content, info, err := readBoundedContent(httpResp, maxBytes)
	resp.Content = content
	resp.ContentInfo = info
	return resp, err
}

// GetComputeFilerefContentBounded reads content from an existing fileref in a
// Compute session with a local byte limit. It is read-only and never assigns,
// replaces, or deletes a fileref. Redirects are not followed.
func (c *Client) GetComputeFilerefContentBounded(ctx context.Context, sessionID string, fileref string, maxBytes int64) (resp ComputeFileContent, err error) {
	if err := requireNonEmpty("sessionID", sessionID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("fileref", fileref); err != nil {
		return resp, err
	}
	if utf8.RuneCountInString(fileref) > 8 {
		return resp, &InvalidParameterError{Parameter: "fileref", Reason: "must not exceed 8 characters"}
	}
	if maxBytes <= 0 {
		return resp, &InvalidParameterError{Parameter: "maxBytes", Reason: "must be greater than zero"}
	}

	httpResp, err := c.do(ctx, "GetComputeFilerefContentBounded", apiCall{
		method:     http.MethodGet,
		path:       c.apiPath("/compute/sessions/%s/filerefs/%s/content", sessionID, fileref),
		accept:     AcceptAnyError,
		rawBody:    true,
		noRedirect: true,
	})
	if err != nil {
		return resp, err
	}
	content, info, err := readBoundedContent(httpResp, maxBytes)
	resp.Content = content
	resp.ContentInfo = info
	return resp, err
}

// ComputeFileDownload describes one streamed Compute file content read.
// Complete is true only after the full response was written and verified.
type ComputeFileDownload struct {
	ContentInfo
	BytesWritten int64
}

// DownloadComputeFileToLimited streams a Compute session file into w with a
// local byte limit. It is suitable for larger TFL outputs that should not be
// buffered in memory. Partial writes, over-limit responses, truncation, and
// unsolicited range responses return an error and leave Complete false.
func (c *Client) DownloadComputeFileToLimited(ctx context.Context, sessionID string, filePath string, w io.Writer, maxBytes int64) (resp ComputeFileDownload, err error) {
	if err := requireNonEmpty("sessionID", sessionID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("filePath", filePath); err != nil {
		return resp, err
	}
	if maxBytes <= 0 {
		return resp, &InvalidParameterError{Parameter: "maxBytes", Reason: "must be greater than zero"}
	}

	httpResp, err := c.do(ctx, "DownloadComputeFileToLimited", apiCall{
		method:     http.MethodGet,
		path:       c.apiPath("/compute/sessions/%s/files/%s/content", sessionID, computeFileSystemPath(filePath)),
		accept:     AcceptAnyError,
		rawBody:    true,
		noRedirect: true,
	})
	if err != nil {
		return resp, err
	}
	info, written, err := streamBoundedContent(httpResp, w, maxBytes)
	resp.ContentInfo = info
	resp.BytesWritten = written
	return resp, err
}

// DownloadComputeFilerefToLimited streams content from an existing fileref into
// w with a local byte limit. It is read-only and never assigns, replaces, or
// deletes a fileref.
func (c *Client) DownloadComputeFilerefToLimited(ctx context.Context, sessionID string, fileref string, w io.Writer, maxBytes int64) (resp ComputeFileDownload, err error) {
	if err := requireNonEmpty("sessionID", sessionID); err != nil {
		return resp, err
	}
	if err := requireNonEmpty("fileref", fileref); err != nil {
		return resp, err
	}
	if utf8.RuneCountInString(fileref) > 8 {
		return resp, &InvalidParameterError{Parameter: "fileref", Reason: "must not exceed 8 characters"}
	}
	if maxBytes <= 0 {
		return resp, &InvalidParameterError{Parameter: "maxBytes", Reason: "must be greater than zero"}
	}

	httpResp, err := c.do(ctx, "DownloadComputeFilerefToLimited", apiCall{
		method:     http.MethodGet,
		path:       c.apiPath("/compute/sessions/%s/filerefs/%s/content", sessionID, fileref),
		accept:     AcceptAnyError,
		rawBody:    true,
		noRedirect: true,
	})
	if err != nil {
		return resp, err
	}
	info, written, err := streamBoundedContent(httpResp, w, maxBytes)
	resp.ContentInfo = info
	resp.BytesWritten = written
	return resp, err
}

// computeFileSystemPath replaces each forward slash with ~fs~ as required by
// the Compute files and fileref path contract. The resulting segment is still
// URL-path-escaped by apiPath.
func computeFileSystemPath(filePath string) string {
	replaced := strings.ReplaceAll(filePath, "/", "~fs~")
	if strings.TrimSpace(replaced) == "" {
		return ""
	}
	return replaced
}
