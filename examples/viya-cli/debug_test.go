package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSASDiagnostics(t *testing.T) {
	t.Parallel()

	log := "NOTE: hello\nERROR: bad option\n  WARNING: check this\nNOTE: done\n"
	diagnostics := parseSASDiagnostics(log, false)
	if len(diagnostics) != 2 {
		t.Fatalf("diagnostics = %#v, want error and warning", diagnostics)
	}
	if diagnostics[0].Severity != "error" || diagnostics[0].Line != 2 {
		t.Fatalf("first diagnostic = %#v, want error on line 2", diagnostics[0])
	}
	if diagnostics[1].Severity != "warning" || diagnostics[1].Line != 3 {
		t.Fatalf("second diagnostic = %#v, want warning on line 3", diagnostics[1])
	}

	withNotes := parseSASDiagnostics(log, true)
	if len(withNotes) != 4 {
		t.Fatalf("diagnostics with notes = %#v, want 4", withNotes)
	}
}

func TestWriteSASArtifacts(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	result := runResult{
		OK:               true,
		ContextID:        "ctx-1",
		SessionID:        "session-1",
		JobID:            "job-1",
		State:            "completed",
		JobConditionCode: 0,
		Log:              "ERROR: check\n",
		Listing:          "listing\n",
	}
	diagnostics := []sasDiagnostic{{Severity: "error", Line: 1, Message: "ERROR: check"}}

	got, err := writeSASArtifacts(dir, "data _null_; run;", result, diagnostics)
	if err != nil {
		t.Fatalf("writeSASArtifacts() error = %v", err)
	}
	if got != filepath.Clean(dir) {
		t.Fatalf("dir = %q, want %q", got, dir)
	}
	for _, name := range []string{"program.sas", "log.txt", "listing.txt", "result.json", "manifest.json"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}

	manifestBytes, err := os.ReadFile(filepath.Join(dir, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var manifest artifactManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest.SessionID != "session-1" || manifest.JobID != "job-1" {
		t.Fatalf("manifest IDs = %#v", manifest)
	}
	if manifest.Diagnostics != 1 || manifest.ProgramSHA256 == "" || manifest.LogSHA256 == "" {
		t.Fatalf("manifest = %#v, want hashes and diagnostics", manifest)
	}
}

func TestSkillsInstall(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	stdout, _, err := executeCLI("skills", "install", "--dir", dir)
	if err != nil {
		t.Fatalf("skills install error = %v, stdout = %s", err, stdout)
	}
	target := filepath.Join(dir, "clinical-stats", "SKILL.md")
	content, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read installed skill: %v", err)
	}
	if !strings.Contains(string(content), "Clinical Statistics") {
		t.Fatalf("skill content = %q, want clinical skill", content)
	}
	if !strings.Contains(stdout, "installed clinical-stats") {
		t.Fatalf("stdout = %q, want install message", stdout)
	}
}

func TestDebugCommandWritesDiagnosticsAndArtifacts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/compute/contexts":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"count":1,"items":[{"id":"ctx-1","name":"SAS Studio"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/compute/contexts/ctx-1/sessions":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"session-1"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/compute/sessions/session-1/jobs":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/compute/sessions/session-1/jobs/job-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1","state":"completed","jobConditionCode":0}`))
		case r.Method == http.MethodGet && r.URL.Path == "/compute/sessions/session-1/jobs/job-1/log":
			_, _ = w.Write([]byte("ERROR: bad option\nWARNING: check this\nNOTE: done\n"))
		case r.Method == http.MethodGet && r.URL.Path == "/compute/sessions/session-1/jobs/job-1/listing":
			_, _ = w.Write([]byte("listing\n"))
		case r.Method == http.MethodDelete && r.URL.Path == "/compute/sessions/session-1":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	artifactDir := t.TempDir()
	stdout, stderr, err := executeCLI("debug",
		"--base-url", server.URL,
		"--access-token", "test-token",
		"--artifact-dir", artifactDir,
		"--include-notes",
		"-o", "json",
		"--code", "data _null_; run;",
	)
	if err != nil {
		t.Fatalf("executeCLI() error = %v, stdout = %s, stderr = %s", err, stdout, stderr)
	}

	var body struct {
		OK          bool            `json:"ok"`
		State       string          `json:"state"`
		Diagnostics []sasDiagnostic `json:"diagnostics"`
		ArtifactDir string          `json:"artifactDir"`
	}
	if err := json.Unmarshal([]byte(stdout), &body); err != nil {
		t.Fatalf("decode stdout: %v", err)
	}
	if !body.OK || body.State != "completed" {
		t.Fatalf("result = %#v, want completed", body)
	}
	if len(body.Diagnostics) != 3 {
		t.Fatalf("diagnostics = %#v, want error/warning/note", body.Diagnostics)
	}
	if body.ArtifactDir != filepath.Clean(artifactDir) {
		t.Fatalf("artifactDir = %q, want %q", body.ArtifactDir, artifactDir)
	}
	if _, err := os.Stat(filepath.Join(artifactDir, "manifest.json")); err != nil {
		t.Fatalf("manifest missing: %v", err)
	}

	artifactDir2 := t.TempDir()
	stdout2, _, err := executeCLI("debug",
		"--base-url", server.URL,
		"--access-token", "test-token",
		"--artifact-dir", artifactDir2,
		"--include-output=false",
		"-o", "json",
		"--code", "data _null_; run;",
	)
	if err != nil {
		t.Fatalf("executeCLI() without output error = %v, stdout = %s", err, stdout2)
	}
	var body2 struct {
		Log string `json:"log"`
	}
	if err := json.Unmarshal([]byte(stdout2), &body2); err != nil {
		t.Fatalf("decode stdout2: %v", err)
	}
	if body2.Log != "" {
		t.Fatalf("log = %q, want it omitted from output", body2.Log)
	}
	logBytes, err := os.ReadFile(filepath.Join(artifactDir2, "log.txt"))
	if err != nil {
		t.Fatalf("read artifact log: %v", err)
	}
	if !strings.Contains(string(logBytes), "ERROR: bad option") {
		t.Fatalf("artifact log = %q, want full log", logBytes)
	}
}

func TestDebugCommandReusesProvidedSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/compute/sessions/session-1/jobs":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/compute/sessions/session-1/jobs/job-1":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"id":"job-1","state":"completed"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/compute/sessions/session-1/jobs/job-1/log":
			_, _ = w.Write([]byte("NOTE: done\n"))
		case r.Method == http.MethodGet && r.URL.Path == "/compute/sessions/session-1/jobs/job-1/listing":
			_, _ = w.Write([]byte("listing\n"))
		default:
			t.Fatalf("unexpected request with provided session: %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()

	stdout, _, err := executeCLI("debug",
		"--base-url", server.URL,
		"--access-token", "test-token",
		"--session-id", "session-1",
		"-o", "json",
		"--code", "data _null_; run;",
	)
	if err != nil {
		t.Fatalf("executeCLI() error = %v, stdout = %s", err, stdout)
	}
	if !strings.Contains(stdout, `"sessionId": "session-1"`) {
		t.Fatalf("stdout = %s, want reused session ID", stdout)
	}
}
