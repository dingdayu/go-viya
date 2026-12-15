package viya

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

const (
	// AcceptVAReportOperations negotiates Visual Analytics report operation results.
	AcceptVAReportOperations = "application/vnd.sas.report.operations.results+json, application/json, " + AcceptSASError
	// ContentTypeVAReportOperations is the request media type for report operations.
	ContentTypeVAReportOperations = "application/vnd.sas.report.operations.request+json"
	// AcceptVAReportContent negotiates the persisted report content document.
	AcceptVAReportContent = "application/vnd.sas.report.content+json, application/json, " + AcceptSASError
)

// ErrVAReportExportPending reports that a Visual Analytics export returned an
// asynchronous continuation instead of bytes. The caller must poll the returned
// job location on a deployment that supports it.
var ErrVAReportExportPending = errors.New("viya: Visual Analytics export is pending")

// VAReportExportPendingError carries the same-origin job location returned for
// an asynchronous export. It unwraps to ErrVAReportExportPending so existing
// errors.Is checks keep working.
type VAReportExportPendingError struct {
	Location string
	JobID    string
}

func (e *VAReportExportPendingError) Error() string {
	if e.JobID != "" {
		return fmt.Sprintf("%v: job %s at %s", ErrVAReportExportPending, e.JobID, e.Location)
	}
	return fmt.Sprintf("%v: %s", ErrVAReportExportPending, e.Location)
}

// Unwrap preserves errors.Is(err, ErrVAReportExportPending).
func (e *VAReportExportPendingError) Unwrap() error { return ErrVAReportExportPending }

// VAReportOperationsRequest is the root object for Visual Analytics report
// operations (addData, changeData, addPage, addObject, setParameterValue).
type VAReportOperationsRequest struct {
	Version            int              `json:"version"`
	ResultFolder       string           `json:"resultFolder,omitempty"`
	ResultReportName   string           `json:"resultReportName,omitempty"`
	ResultNameConflict string           `json:"resultNameConflict,omitempty"`
	Operations         []map[string]any `json:"operations"`
}

// VAReportCopyRequest creates a copy of an existing report without modifying
// the source template.
type VAReportCopyRequest struct {
	ResultFolder       string `json:"resultFolder,omitempty"`
	ResultReportName   string `json:"resultReportName,omitempty"`
	ResultNameConflict string `json:"resultNameConflict,omitempty"`
}

// VAReportOperationsResponse is the result of a report create, copy, or update.
type VAReportOperationsResponse struct {
	ID               string           `json:"id,omitempty"`
	Version          int              `json:"version,omitempty"`
	ResultReportID   string           `json:"resultReportId,omitempty"`
	ResultReportName string           `json:"resultReportName,omitempty"`
	ResultReportURI  string           `json:"resultReportUri,omitempty"`
	ResultFolderURI  string           `json:"resultFolderUri,omitempty"`
	Status           string           `json:"status,omitempty"`
	Messages         []string         `json:"messages,omitempty"`
	Operations       []map[string]any `json:"operations,omitempty"`
}

// VAReportImageOptions configures a Visual Analytics PNG export.
type VAReportImageOptions struct {
	ReportObject string
	Size         string
	WaitSeconds  int
}

// VAReportPDFOptions configures a Visual Analytics PDF export.
type VAReportPDFOptions struct {
	ReportObjects string
	WaitSeconds   int
}

// CreateVAReport creates a report by applying operations sequentially.
func (c *Client) CreateVAReport(ctx context.Context, req VAReportOperationsRequest) (resp VAReportOperationsResponse, err error) {
	_, err = c.do(ctx, "CreateVAReport", apiCall{
		method:      http.MethodPost,
		path:        "/visualAnalytics/reports",
		accept:      AcceptVAReportOperations,
		contentType: ContentTypeVAReportOperations,
		body:        req,
		result:      &resp,
	})
	return resp, err
}

// CopyVAReport creates a new report from an existing report without modifying
// the source. The source report is identified by reportID.
func (c *Client) CopyVAReport(ctx context.Context, reportID string, req VAReportCopyRequest) (resp VAReportOperationsResponse, err error) {
	if err := requireNonEmpty("reportID", reportID); err != nil {
		return resp, err
	}
	_, err = c.do(ctx, "CopyVAReport", apiCall{
		method:      http.MethodPut,
		path:        c.apiPath("/visualAnalytics/reports/%s/copy", reportID),
		accept:      AcceptVAReportOperations,
		contentType: ContentTypeVAReportOperations,
		body:        req,
		result:      &resp,
	})
	return resp, err
}

// UpdateVAReport applies operations to an existing report. etag is optional;
// when set it is sent as If-Match so the update cannot overwrite a concurrent
// change.
func (c *Client) UpdateVAReport(ctx context.Context, reportID string, req VAReportOperationsRequest, etag string) (resp VAReportOperationsResponse, err error) {
	if err := requireNonEmpty("reportID", reportID); err != nil {
		return resp, err
	}
	_, err = c.do(ctx, "UpdateVAReport", apiCall{
		method:      http.MethodPut,
		path:        c.apiPath("/visualAnalytics/reports/%s", reportID),
		accept:      AcceptVAReportOperations,
		contentType: ContentTypeVAReportOperations,
		body:        req,
		ifMatch:     etag,
		result:      &resp,
	})
	return resp, err
}

// GetVAReportMetadata returns report metadata and its current ETag.
func (c *Client) GetVAReportMetadata(ctx context.Context, reportID string) (metadata map[string]any, etag string, err error) {
	if err := requireNonEmpty("reportID", reportID); err != nil {
		return nil, "", err
	}
	resp, err := c.do(ctx, "GetVAReportMetadata", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/reports/reports/%s", reportID),
		accept: AcceptJSONError,
		result: &metadata,
	})
	if err != nil {
		return nil, "", err
	}
	return metadata, resp.Header().Get("ETag"), nil
}

// GetVAReportContent returns the persisted report definition document from the
// Reports service. The caller must still verify data bindings structurally; a
// successful response is not a binding check.
func (c *Client) GetVAReportContent(ctx context.Context, reportID string) (content map[string]any, err error) {
	if err := requireNonEmpty("reportID", reportID); err != nil {
		return nil, err
	}
	_, err = c.do(ctx, "GetVAReportContent", apiCall{
		method: http.MethodGet,
		path:   c.apiPath("/reports/reports/%s/content", reportID),
		accept: AcceptVAReportContent,
		result: &content,
	})
	return content, err
}

// CreateVAReportFromTemplate derives a new report from a template while
// applying the operations in the same request. The Visual Analytics report
// operation contract treats the presence of resultFolder/resultReportName as a
// request to create a new report, so the template is never modified and the new
// report is not exposed with a partially applied binding.
func (c *Client) CreateVAReportFromTemplate(ctx context.Context, templateID string, req VAReportOperationsRequest, etag string) (resp VAReportOperationsResponse, err error) {
	if err := requireNonEmpty("templateID", templateID); err != nil {
		return resp, err
	}
	if strings.TrimSpace(req.ResultFolder) == "" && strings.TrimSpace(req.ResultReportName) == "" {
		return resp, fmt.Errorf("creating a report from template %s requires resultFolder or resultReportName", templateID)
	}
	_, err = c.do(ctx, "CreateVAReportFromTemplate", apiCall{
		method:      http.MethodPut,
		path:        c.apiPath("/visualAnalytics/reports/%s", templateID),
		accept:      AcceptVAReportOperations,
		contentType: ContentTypeVAReportOperations,
		body:        req,
		ifMatch:     etag,
		result:      &resp,
	})
	return resp, err
}

// ExportVAReportPNG exports a PNG of the report or one report object.
//
// A 303 response means the deployment chose asynchronous rendering; the caller
// gets ErrVAReportExportPending and must not pretend an image was produced.
func (c *Client) ExportVAReportPNG(ctx context.Context, reportID string, opts VAReportImageOptions) (content []byte, contentType string, err error) {
	if err := requireNonEmpty("reportID", reportID); err != nil {
		return nil, "", err
	}
	size := opts.Size
	if size == "" {
		size = "1200px,900px"
	}
	query := map[string]string{"size": size}
	if opts.ReportObject != "" {
		query["reportObject"] = opts.ReportObject
	}
	if opts.WaitSeconds > 0 {
		query["wait"] = fmt.Sprint(opts.WaitSeconds)
	}
	resp, err := c.do(ctx, "ExportVAReportPNG", apiCall{
		method:     http.MethodGet,
		path:       c.apiPath("/visualAnalytics/reports/%s/png", reportID),
		accept:     "image/png, " + AcceptSASError,
		query:      query,
		rawBody:    true,
		noRedirect: true,
	})
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode() == http.StatusSeeOther {
		return nil, "", c.vaExportPendingError(resp.Header().Get("Location"))
	}
	contentType = resp.Header().Get("Content-Type")
	if !strings.HasPrefix(strings.ToLower(contentType), "image/png") {
		return nil, contentType, fmt.Errorf("expected image/png from report export, got %q; refusing to write a non-PNG result", contentType)
	}
	defer resp.Body.Close()
	content, err = readAllLimited(resp.Body)
	if err != nil {
		return nil, contentType, fmt.Errorf("read report image: %w", err)
	}
	if !validPNG(content) {
		return nil, contentType, fmt.Errorf("report export is not a complete PNG image")
	}
	return content, contentType, nil
}

// ExportVAReportPDF exports a PDF of the report.
func (c *Client) ExportVAReportPDF(ctx context.Context, reportID string, opts VAReportPDFOptions) (content []byte, err error) {
	if err := requireNonEmpty("reportID", reportID); err != nil {
		return nil, err
	}
	query := map[string]string{}
	if opts.ReportObjects != "" {
		query["reportObjects"] = opts.ReportObjects
	}
	if opts.WaitSeconds > 0 {
		query["wait"] = fmt.Sprint(opts.WaitSeconds)
	}
	resp, err := c.do(ctx, "ExportVAReportPDF", apiCall{
		method:     http.MethodGet,
		path:       c.apiPath("/visualAnalytics/reports/%s/pdf", reportID),
		accept:     "application/pdf, " + AcceptSASError,
		query:      query,
		rawBody:    true,
		noRedirect: true,
	})
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() == http.StatusSeeOther {
		return nil, c.vaExportPendingError(resp.Header().Get("Location"))
	}
	contentType := resp.Header().Get("Content-Type")
	if !strings.HasPrefix(strings.ToLower(contentType), "application/pdf") {
		return nil, fmt.Errorf("expected application/pdf from report export, got %q", contentType)
	}
	defer resp.Body.Close()
	content, err = readAllLimited(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read report PDF: %w", err)
	}
	if !bytes.HasPrefix(content, []byte("%PDF-")) || !bytes.Contains(content, []byte("%%EOF")) {
		return nil, fmt.Errorf("report export is not a complete PDF document")
	}
	return content, nil
}

// vaExportPendingError resolves the asynchronous job location and refuses a
// cross-origin or user-info link before it is handed to the caller.
func (c *Client) vaExportPendingError(location string) error {
	trimmed := strings.TrimSpace(location)
	if trimmed == "" {
		return fmt.Errorf("%w: export returned 303 without a Location", ErrVAReportExportPending)
	}
	resolved, err := c.Resolve(trimmed)
	if err != nil {
		return fmt.Errorf("asynchronous export returned an unsafe job location: %w", err)
	}
	jobID := ""
	if segments := strings.Split(strings.Trim(resolved.Path, "/"), "/"); len(segments) > 0 {
		jobID = segments[len(segments)-1]
	}
	return &VAReportExportPendingError{Location: resolved.String(), JobID: jobID}
}

// validPNG requires the PNG signature plus an IHDR chunk and an IEND chunk.
// A bare signature is not a rendered image.
func validPNG(content []byte) bool {
	signature := []byte("\x89PNG\r\n\x1a\n")
	if len(content) < 45 || !bytes.HasPrefix(content, signature) {
		return false
	}
	if string(content[12:16]) != "IHDR" {
		return false
	}
	return bytes.Contains(content[33:], []byte("IEND"))
}

func readAllLimited(r io.Reader) ([]byte, error) {
	const maxReportBytes = 256 << 20
	content, err := io.ReadAll(io.LimitReader(r, maxReportBytes+1))
	if err != nil {
		return nil, err
	}
	if len(content) > maxReportBytes {
		return nil, fmt.Errorf("report export exceeds the %d byte local limit; treat the download as incomplete", maxReportBytes)
	}
	return content, nil
}
