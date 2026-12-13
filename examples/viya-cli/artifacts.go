package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

type artifactManifest struct {
	Kind             string `json:"kind,omitempty"`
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

// writeSASArtifacts writes the program, Compute output, result, and manifest for
// one SAS execution. kind identifies the calling command so a bundle can be told
// apart without reading result.json.
func writeSASArtifacts(dir string, kind string, program string, result runResult, diagnostics []sasDiagnostic) (string, error) {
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

	resultJSON, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode result.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "result.json"), resultJSON, 0o600); err != nil {
		return "", fmt.Errorf("write result.json: %w", err)
	}

	manifest := artifactManifest{
		Kind:             kind,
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

type workflowArtifactManifest struct {
	Kind        string                 `json:"kind"`
	CreatedAt   string                 `json:"createdAt"`
	Name        string                 `json:"name,omitempty"`
	PlanPath    string                 `json:"planPath,omitempty"`
	PlanSHA256  string                 `json:"planSha256"`
	ContextID   string                 `json:"contextId,omitempty"`
	ContextName string                 `json:"contextName,omitempty"`
	SessionID   string                 `json:"sessionId,omitempty"`
	Sessions    []workflowSessionInfo  `json:"sessions,omitempty"`
	Steps       []workflowArtifactStep `json:"steps,omitempty"`
	Warnings    []string               `json:"warnings,omitempty"`
	Error       string                 `json:"error,omitempty"`
}

type workflowArtifactStep struct {
	Kind             string                 `json:"kind,omitempty"`
	Name             string                 `json:"name,omitempty"`
	File             string                 `json:"file,omitempty"`
	Path             string                 `json:"path,omitempty"`
	SessionID        string                 `json:"sessionId,omitempty"`
	JobID            string                 `json:"jobId,omitempty"`
	State            string                 `json:"state,omitempty"`
	JobConditionCode int                    `json:"jobConditionCode"`
	ProgramSHA256    string                 `json:"programSha256,omitempty"`
	LogSHA256        string                 `json:"logSha256,omitempty"`
	ListingSHA256    string                 `json:"listingSha256,omitempty"`
	Error            string                 `json:"error,omitempty"`
	Children         []workflowArtifactStep `json:"children,omitempty"`
}

// writeWorkflowArtifacts writes a workflow bundle:
//
//	manifest.json      workflow-level hashes, sessions, and step index
//	result.json        the same result the command prints as JSON
//	plan.<ext>         copy of the input workflow plan
//	steps/NN-name/     program.sas, log.txt, listing.txt per executed step
func writeWorkflowArtifacts(dir string, planPath string, planContent []byte, result workflowRunResult) (string, error) {
	if dir == "" {
		return "", nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create artifact directory: %w", err)
	}

	planName := "plan"
	if ext := strings.ToLower(filepath.Ext(planPath)); ext != "" {
		planName += ext
	} else {
		planName += ".txt"
	}
	if err := os.WriteFile(filepath.Join(dir, planName), planContent, 0o600); err != nil {
		return "", fmt.Errorf("write %s: %w", planName, err)
	}

	resultJSON, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return "", fmt.Errorf("encode result.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "result.json"), resultJSON, 0o600); err != nil {
		return "", fmt.Errorf("write result.json: %w", err)
	}

	index := 0
	steps, err := writeWorkflowStepArtifacts(dir, result.Steps, &index)
	if err != nil {
		return "", err
	}

	manifest := workflowArtifactManifest{
		Kind:        "workflow",
		CreatedAt:   time.Now().UTC().Format(time.RFC3339),
		Name:        result.Name,
		PlanPath:    planPath,
		PlanSHA256:  sha256HexBytes(planContent),
		ContextID:   result.ContextID,
		ContextName: result.ContextName,
		SessionID:   result.SessionID,
		Sessions:    result.Sessions,
		Steps:       steps,
		Warnings:    result.Warnings,
		Error:       result.Error,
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

func writeWorkflowStepArtifacts(dir string, nodes []workflowNodeResult, index *int) ([]workflowArtifactStep, error) {
	steps := make([]workflowArtifactStep, 0, len(nodes))
	for _, node := range nodes {
		if node.Kind == "parallel" {
			children, err := writeWorkflowStepArtifacts(dir, node.Children, index)
			if err != nil {
				return nil, err
			}
			steps = append(steps, workflowArtifactStep{
				Kind:     "parallel",
				Name:     node.Name,
				Error:    node.Error,
				Children: children,
			})
			continue
		}
		(*index)++
		step := workflowArtifactStep{
			Kind:             node.Kind,
			Name:             node.Name,
			File:             node.File,
			Path:             node.Path,
			SessionID:        node.SessionID,
			JobID:            node.JobID,
			State:            node.State,
			JobConditionCode: node.JobConditionCode,
			ProgramSHA256:    sha256Hex(node.Program),
			LogSHA256:        sha256Hex(node.LogText),
			ListingSHA256:    sha256Hex(node.ListingText),
			Error:            node.Error,
		}
		stepDir := filepath.Join(dir, "steps", fmt.Sprintf("%02d-%s", *index, sanitizeArtifactName(node.Name)))
		if err := os.MkdirAll(stepDir, 0o700); err != nil {
			return nil, fmt.Errorf("create step artifact directory: %w", err)
		}
		if err := writeStepArtifactFiles(stepDir, node); err != nil {
			return nil, err
		}
		steps = append(steps, step)
	}
	return steps, nil
}

func writeStepArtifactFiles(dir string, node workflowNodeResult) error {
	if err := os.WriteFile(filepath.Join(dir, "program.sas"), []byte(node.Program), 0o600); err != nil {
		return fmt.Errorf("write step program.sas: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "log.txt"), []byte(node.LogText), 0o600); err != nil {
		return fmt.Errorf("write step log.txt: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "listing.txt"), []byte(node.ListingText), 0o600); err != nil {
		return fmt.Errorf("write step listing.txt: %w", err)
	}
	resultJSON, err := json.MarshalIndent(node, "", "  ")
	if err != nil {
		return fmt.Errorf("encode step result.json: %w", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "result.json"), resultJSON, 0o600); err != nil {
		return fmt.Errorf("write step result.json: %w", err)
	}
	return nil
}

func sanitizeArtifactName(name string) string {
	name = strings.TrimSpace(name)
	var builder strings.Builder
	lastDash := false
	for _, r := range name {
		if r > unicode.MaxASCII || !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.') {
			if !lastDash {
				builder.WriteByte('-')
				lastDash = true
			}
			continue
		}
		builder.WriteRune(r)
		lastDash = false
	}
	cleaned := strings.Trim(builder.String(), "-.")
	if cleaned == "" {
		cleaned = "step"
	}
	if len(cleaned) > 60 {
		cleaned = cleaned[:60]
	}
	return cleaned
}

func sha256Hex(value string) string {
	return sha256HexBytes([]byte(value))
}

func sha256HexBytes(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}
