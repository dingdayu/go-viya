package viya

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestCopyVAReportUsesCopyPathAndAbortConflict(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodPut; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/visualAnalytics/reports/template-1/copy"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Content-Type"), ContentTypeVAReportOperations; got != want {
			t.Fatalf("Content-Type = %q, want %q", got, want)
		}
		var body VAReportCopyRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.ResultNameConflict != "abort" || body.ResultReportName != "AE Dashboard" {
			t.Fatalf("body = %#v, want abort and target name", body)
		}
		w.Header().Set("Content-Type", "application/vnd.sas.report.operations.results+json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"resultReportId":"new-1","resultReportName":"AE Dashboard","resultFolderUri":"/folders/folders/x"}`))
	}))
	defer server.Close()

	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	resp, err := client.CopyVAReport(t.Context(), "template-1", VAReportCopyRequest{
		ResultReportName:   "AE Dashboard",
		ResultFolder:       "/folders/folders/x",
		ResultNameConflict: "abort",
	})
	if err != nil {
		t.Fatalf("CopyVAReport() error = %v", err)
	}
	if resp.ResultReportID != "new-1" {
		t.Fatalf("resultReportId = %q", resp.ResultReportID)
	}
}

func TestUpdateVAReportSendsIfMatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Header.Get("If-Match"), `"etag-1"`; got != want {
			t.Fatalf("If-Match = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "application/vnd.sas.report.operations.results+json")
		_, _ = w.Write([]byte(`{"resultReportId":"r-1","status":"success"}`))
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	resp, err := client.UpdateVAReport(t.Context(), "r-1", VAReportOperationsRequest{Version: 1}, `"etag-1"`)
	if err != nil || resp.Status != "success" {
		t.Fatalf("UpdateVAReport() resp=%#v err=%v", resp, err)
	}
}

func TestExportVAReportPNGValidatesMediaTypeAndScope(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Query().Get("reportObject"), "AE Table"; got != want {
			t.Fatalf("reportObject = %q, want %q", got, want)
		}
		if got, want := r.URL.Query().Get("size"), "800px,600px"; got != want {
			t.Fatalf("size = %q, want %q", got, want)
		}
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(minimalPNG())
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	content, mediaType, err := client.ExportVAReportPNG(t.Context(), "r-1", VAReportImageOptions{ReportObject: "AE Table", Size: "800px,600px"})
	if err != nil {
		t.Fatalf("ExportVAReportPNG() error = %v", err)
	}
	if !validPNG(content) || mediaType != "image/png" {
		t.Fatalf("content=%q mediaType=%q", content, mediaType)
	}
}

func minimalPNG() []byte {
	// Signature + a minimal IHDR chunk + an IEND chunk. The CRCs are not
	// relevant to the transport-level completeness check.
	content := []byte("\x89PNG\r\n\x1a\n")
	content = append(content, 0, 0, 0, 13)
	content = append(content, []byte("IHDR")...)
	content = append(content, 0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0)
	content = append(content, 0, 0, 0, 0)
	content = append(content, 0, 0, 0, 0)
	content = append(content, []byte("IEND")...)
	content = append(content, 0, 0, 0, 0)
	return content
}

func TestExportVAReportPNGRejectsSignatureOnly(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("\x89PNG\r\n\x1a\n"))
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	if _, _, err := client.ExportVAReportPNG(t.Context(), "r-1", VAReportImageOptions{}); err == nil {
		t.Fatal("ExportVAReportPNG() accepted a signature-only PNG")
	}
}

func TestExportVAReportPNGRejectsNonImageAndAsync(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"message":"not an image"}`))
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	if _, _, err := client.ExportVAReportPNG(t.Context(), "r-1", VAReportImageOptions{}); err == nil {
		t.Fatal("ExportVAReportPNG() error = nil, want media type failure")
	}
}

func TestExportVAReportPNGReportsAsyncAsPending(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "/visualAnalytics/jobs/job-1")
		w.WriteHeader(http.StatusSeeOther)
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	_, _, err := client.ExportVAReportPNG(t.Context(), "r-1", VAReportImageOptions{})
	if !errors.Is(err, ErrVAReportExportPending) {
		t.Fatalf("error = %v, want ErrVAReportExportPending", err)
	}
	var pending *VAReportExportPendingError
	if !errors.As(err, &pending) {
		t.Fatalf("error = %T, want *VAReportExportPendingError", err)
	}
	if pending.JobID != "job-1" || !strings.HasSuffix(pending.Location, "/visualAnalytics/jobs/job-1") {
		t.Fatalf("pending = %#v", pending)
	}
}

func TestExportVAReportPNGRejectsCrossOriginPendingLocation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://evil.example/jobs/job-1")
		w.WriteHeader(http.StatusSeeOther)
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	_, _, err := client.ExportVAReportPNG(t.Context(), "r-1", VAReportImageOptions{})
	if err == nil || !errors.Is(err, ErrUnsafeLink) {
		t.Fatalf("error = %v, want ErrUnsafeLink", err)
	}
}

func TestGetVAReportContentUsesReportsServiceContract(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/reports/reports/r-1/content"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		if got := r.Header.Get("Accept"); !strings.Contains(got, "application/vnd.sas.report.content+json") {
			t.Fatalf("Accept = %q, want report content media type", got)
		}
		w.Header().Set("Content-Type", "application/vnd.sas.report.content+json")
		_, _ = w.Write([]byte(`{"dataSources":[{"casResource":{"server":"cas","library":"Public","table":"AE"}}]}`))
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	content, err := client.GetVAReportContent(t.Context(), "r-1")
	if err != nil {
		t.Fatalf("GetVAReportContent() error = %v", err)
	}
	if len(content) == 0 {
		t.Fatal("content is empty")
	}
}

func TestCreateVAReportFromTemplateAppliesOperationsInOneRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.Method, http.MethodPut; got != want {
			t.Fatalf("method = %q, want %q", got, want)
		}
		if got, want := r.URL.Path, "/visualAnalytics/reports/template-1"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		var body VAReportOperationsRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if body.ResultFolder == "" || body.ResultReportName != "New" || len(body.Operations) != 1 {
			t.Fatalf("body = %#v", body)
		}
		w.Header().Set("Content-Type", "application/vnd.sas.report.operations.results+json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"resultReportId":"new-1","status":"success"}`))
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	resp, err := client.CreateVAReportFromTemplate(t.Context(), "template-1", VAReportOperationsRequest{
		Version:          1,
		ResultFolder:     "/folders/folders/x",
		ResultReportName: "New",
		Operations:       []map[string]any{{"setParameterValue": map[string]any{"name": "P", "value": "1"}}},
	}, "")
	if err != nil {
		t.Fatalf("CreateVAReportFromTemplate() error = %v", err)
	}
	if resp.ResultReportID != "new-1" {
		t.Fatalf("result = %#v", resp)
	}
}

func TestExportVAReportPDFRejectsTruncatedDocument(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write([]byte("%PDF-1.7\npartial"))
	}))
	defer server.Close()
	u, _ := url.Parse(server.URL)
	client := NewClient(t.Context(), WithBaseURL(u))
	if _, err := client.ExportVAReportPDF(t.Context(), "r-1", VAReportPDFOptions{}); err == nil {
		t.Fatal("ExportVAReportPDF() error = nil, want truncated PDF failure")
	}
}
