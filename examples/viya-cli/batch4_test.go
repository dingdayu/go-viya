package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

func writeReportSpec(t *testing.T, content string) string {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "dashboard.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write report spec: %v", err)
	}
	return path
}

func TestReportsPlanDoesNotWrite(t *testing.T) {
	var calls int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		t.Fatalf("plan made a request: %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()

	spec := writeReportSpec(t, `version: 1
templateReportId: template-1
name: ADAE Dashboard
targetFolder: /folders/folders/x
dataSource:
  server: cas-shared-default
  library: Public
  table: ADAE_SUMMARY
parameters:
  P_VALUE: "0.05"
`)
	stdout, _, err := executeCLI("reports", "--base-url", server.URL, "--access-token", "t", "-o", "json",
		"plan", "--file", spec)
	if err != nil {
		t.Fatalf("reports plan error = %v; stdout=%s", err, stdout)
	}
	if atomic.LoadInt32(&calls) != 0 {
		t.Fatalf("plan made %d requests, want zero", calls)
	}
	if !strings.Contains(stdout, `"mode": "template-copy"`) || !strings.Contains(stdout, "ADAE_SUMMARY") {
		t.Fatalf("stdout = %s, want resolved template plan", stdout)
	}
}

func TestReportsCreateFromTemplateCopiesThenBindsAndVerifies(t *testing.T) {
	var copyCalled, templateUpdated bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/visualAnalytics/reports/template-1/copy":
			copyCalled = true
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode copy: %v", err)
			}
			if body["resultNameConflict"] != "abort" {
				t.Fatalf("resultNameConflict = %v, want abort", body["resultNameConflict"])
			}
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"resultReportId":"new-1","resultReportName":"AE Dashboard","resultFolderUri":"/folders/folders/x"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/visualAnalytics/reports/template-1":
			templateUpdated = true
			t.Fatalf("template report was modified")
		case r.Method == http.MethodGet && r.URL.Path == "/visualAnalytics/reports/new-1":
			w.Header().Set("ETag", `"e1"`)
			_, _ = w.Write([]byte(`{"id":"new-1","name":"AE Dashboard"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/visualAnalytics/reports/new-1":
			if got, want := r.Header.Get("If-Match"), `"e1"`; got != want {
				t.Fatalf("If-Match = %q, want %q", got, want)
			}
			_, _ = w.Write([]byte(`{"resultReportId":"new-1","status":"success"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/visualAnalytics/reports/new-1/content":
			_, _ = w.Write([]byte(`{"dataSources":[{"table":"ADAE_SUMMARY"}],"parameters":[{"name":"P_VALUE","value":"0.05"}]}`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	spec := writeReportSpec(t, `version: 1
templateReportId: template-1
name: AE Dashboard
targetFolder: /folders/folders/x
dataSource:
  server: cas-shared-default
  library: Public
  table: ADAE_SUMMARY
parameters:
  P_VALUE: "0.05"
`)
	stdout, _, err := executeCLI("reports", "--base-url", server.URL, "--access-token", "t", "-o", "json",
		"create", "--file", spec)
	if err != nil {
		t.Fatalf("reports create error = %v; stdout=%s", err, stdout)
	}
	if !copyCalled || templateUpdated {
		t.Fatalf("copyCalled=%t templateUpdated=%t, want copy only", copyCalled, templateUpdated)
	}
	var result reportCreateResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("decode stdout: %v", err)
	}
	if !result.OK || !result.Verified || result.ReportID != "new-1" {
		t.Fatalf("result = %#v, want verified new report", result)
	}
}

func TestReportsCreateNameConflictFailsWithoutOverwrite(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/visualAnalytics/reports/template-1/copy" {
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"message":"exists"}`))
			return
		}
		t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
	}))
	defer server.Close()

	spec := writeReportSpec(t, `version: 1
templateReportId: template-1
name: Existing Dashboard
`)
	stdout, _, err := executeCLI("reports", "--base-url", server.URL, "--access-token", "t", "-o", "json",
		"create", "--file", spec)
	if err == nil {
		t.Fatalf("reports create error = nil, want conflict; stdout=%s", stdout)
	}
	var result reportCreateResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("decode stdout: %v", err)
	}
	if result.OK || !strings.Contains(result.Error, "already exists") {
		t.Fatalf("result = %#v, want name conflict", result)
	}
}

func TestReportsCreateFailsWhenBindingIsNotVerified(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/visualAnalytics/reports/template-1/copy":
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"resultReportId":"new-1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/visualAnalytics/reports/new-1":
			w.Header().Set("ETag", `"e1"`)
			_, _ = w.Write([]byte(`{"id":"new-1"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/visualAnalytics/reports/new-1":
			_, _ = w.Write([]byte(`{"resultReportId":"new-1","status":"success"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/visualAnalytics/reports/new-1/content":
			_, _ = w.Write([]byte(`{"dataSources":[{"table":"TEMPLATE_TABLE"}]}`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	spec := writeReportSpec(t, `version: 1
templateReportId: template-1
name: AE Dashboard
dataSource:
  server: cas
  library: Public
  table: ADAE_SUMMARY
`)
	stdout, _, err := executeCLI("reports", "--base-url", server.URL, "--access-token", "t", "-o", "json",
		"create", "--file", spec)
	if err == nil {
		t.Fatalf("reports create error = nil, want unverified binding failure; stdout=%s", stdout)
	}
	var result reportCreateResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("decode stdout: %v", err)
	}
	if result.Verified || !strings.Contains(result.Error, "does not reference") {
		t.Fatalf("result = %#v, want binding verification failure", result)
	}
}

func TestReportsCreateFromScratchUsesLimitedObjects(t *testing.T) {
	var operations []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/visualAnalytics/reports":
			var body struct {
				Operations []map[string]any `json:"operations"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Fatalf("decode create: %v", err)
			}
			operations = body.Operations
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte(`{"resultReportId":"new-scratch","status":"success"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/visualAnalytics/reports/new-scratch/content":
			_, _ = w.Write([]byte(`{"dataSources":[{"table":"SUMMARY"}],"objects":[{"type":"barChart"}]}`))
		default:
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	spec := writeReportSpec(t, `version: 1
name: Scratch Dashboard
dataSource:
  server: cas
  library: Public
  table: SUMMARY
pages:
  - name: Page 1
objects:
  - type: barChart
    page: Page 1
`)
	stdout, _, err := executeCLI("reports", "--base-url", server.URL, "--access-token", "t", "-o", "json",
		"create", "--file", spec)
	if err != nil {
		t.Fatalf("reports create error = %v; stdout=%s", err, stdout)
	}
	var result reportCreateResult
	if err := json.Unmarshal([]byte(stdout), &result); err != nil {
		t.Fatalf("decode stdout: %v", err)
	}
	if !result.Verified || len(operations) < 3 {
		t.Fatalf("result=%#v operations=%#v, want verified from-scratch report", result, operations)
	}
}

func TestReportsPlanRejectsUnsupportedObjectType(t *testing.T) {
	spec := writeReportSpec(t, `version: 1
name: From Scratch
dataSource:
  server: cas
  library: Public
  table: SUMMARY
objects:
  - type: neuralNetwork
`)
	stdout, _, err := executeCLI("reports", "plan", "--file", spec, "-o", "json")
	if err == nil {
		t.Fatalf("reports plan error = nil, want capability boundary; stdout=%s", stdout)
	}
	if !strings.Contains(stdout, "outside the verified capability boundary") {
		t.Fatalf("stdout = %s, want explicit capability boundary", stdout)
	}
}

func TestReportsPreviewRejectsFilterWithoutRequest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("preview made a request despite unsupported filter: %s", r.URL.Path)
	}))
	defer server.Close()

	out := filepath.Join(t.TempDir(), "out.png")
	stdout, _, err := executeCLI("reports", "--base-url", server.URL, "--access-token", "t", "-o", "json",
		"preview", "--id", "r-1", "--format", "png", "--filter", "AGE>50", "--out", out)
	if err == nil {
		t.Fatalf("preview error = nil, want unsupported filter; stdout=%s", stdout)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatal("preview wrote a file for an unsupported filter")
	}
}

func TestReportsPreviewFailureDoesNotFallBackToWholeReport(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"message":"render failed"}`))
	}))
	defer server.Close()

	out := filepath.Join(t.TempDir(), "out.png")
	stdout, _, err := executeCLI("reports", "--base-url", server.URL, "--access-token", "t", "-o", "json",
		"preview", "--id", "r-1", "--format", "png", "--object", "AE Table", "--out", out)
	if err == nil {
		t.Fatalf("preview error = nil, want render failure; stdout=%s", stdout)
	}
	if _, statErr := os.Stat(out); !os.IsNotExist(statErr) {
		t.Fatal("preview wrote a file after render failure")
	}
}
