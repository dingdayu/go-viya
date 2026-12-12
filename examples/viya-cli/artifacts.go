package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type artifactManifest struct {
	CreatedAt        string `json:"createdAt"`
	ProgramSHA256    string `json:"programSha256"`
	LogSHA256        string `json:"logSha256"`
	ListingSHA256    string `json:"listingSha256"`
	ContextID        string `json:"contextId,omitempty"`
	ContextName      string `json:"contextName,omitempty"`
	SessionID        string `json:"sessionId,omitempty"`
	JobID            string `json:"jobId,omitempty"`
	State            string `json:"state,omitempty"`
	JobConditionCode int    `json:"jobConditionCode"`
	Diagnostics      int    `json:"diagnostics"`
}

func writeSASArtifacts(dir string, program string, result runResult, diagnostics []sasDiagnostic) (string, error) {
	if dir == "" {
		return "", nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create artifact directory: %w", err)
	}

	if err := os.WriteFile(filepath.Join(dir, "program.sas"), []byte(program), 0o600); err != nil {
		return "", fmt.Errorf("write program.sas: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "log.txt"), []byte(result.Log), 0o600); err != nil {
		return "", fmt.Errorf("write log.txt: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "listing.txt"), []byte(result.Listing), 0o600); err != nil {
		return "", fmt.Errorf("write listing.txt: %w", err)
	}

	resultJSON, err := json.MarshalIndent(struct {
		runResult
		Diagnostics []sasDiagnostic `json:"diagnostics,omitempty"`
	}{runResult: result, Diagnostics: diagnostics}, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode result.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "result.json"), resultJSON, 0o600); err != nil {
		return "", fmt.Errorf("write result.json: %w", err)
	}

	manifest := artifactManifest{
		CreatedAt:        time.Now().UTC().Format(time.RFC3339),
		ProgramSHA256:    sha256Hex(program),
		LogSHA256:        sha256Hex(result.Log),
		ListingSHA256:    sha256Hex(result.Listing),
		ContextID:        result.ContextID,
		ContextName:      result.ContextName,
		SessionID:        result.SessionID,
		JobID:            result.JobID,
		State:            result.State,
		JobConditionCode: result.JobConditionCode,
		Diagnostics:      len(diagnostics),
	}
	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode manifest.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), manifestJSON, 0o600); err != nil {
		return "", fmt.Errorf("write manifest.json: %w", err)
	}

	return filepath.Clean(dir), nil
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
