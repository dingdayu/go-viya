package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/dingdayu/go-viya"
)

type staticTokenProvider string

func (p staticTokenProvider) Token(context.Context) (string, error) {
	if p == "" {
		return "", viya.ErrViyaAuthFailed
	}
	return string(p), nil
}

type runResult struct {
	SchemaVersion     int             `json:"schemaVersion"`
	OK                bool            `json:"ok"`
	RunID             string          `json:"runId,omitempty"`
	ContextID         string          `json:"contextId,omitempty"`
	ContextName       string          `json:"contextName,omitempty"`
	ContextSource     string          `json:"contextSource,omitempty"`
	SessionID         string          `json:"sessionId,omitempty"`
	SessionReused     bool            `json:"sessionReused,omitempty"`
	JobID             string          `json:"jobId,omitempty"`
	State             string          `json:"state,omitempty"`
	Status            string          `json:"status,omitempty"`
	JobConditionCode  int             `json:"jobConditionCode"`
	JobConditionKnown bool            `json:"jobConditionKnown"`
	SYSCC             *int            `json:"syscc,omitempty"`
	Log               string          `json:"log,omitempty"`
	Listing           string          `json:"listing,omitempty"`
	Diagnostics       []sasDiagnostic `json:"diagnostics,omitempty"`
	QC                qcSummary       `json:"qc"`
	Evidence          evidenceBundle  `json:"evidence"`
	ArtifactDir       string          `json:"artifactDir,omitempty"`
	ArtifactError     string          `json:"artifactError,omitempty"`
	ErrorCode         string          `json:"errorCode,omitempty"`
	Phase             string          `json:"phase,omitempty"`
	Resume            *resumeInfo     `json:"resume,omitempty"`
	Warnings          []string        `json:"warnings,omitempty"`
	Error             string          `json:"error,omitempty"`
}

type casResult struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

type commandResult struct {
	OK    bool   `json:"ok"`
	Data  any    `json:"data,omitempty"`
	Error string `json:"error,omitempty"`
}

type cliIO struct {
	stdout io.Writer
	stderr io.Writer
	stdin  io.Reader
}

type runOptions struct {
	code          string
	file          string
	artifactDir   string
	includeNotes  bool
	failOnWarning bool
	qcPolicy      string
	printLog      bool
	cfg           cliConfig
}

type casOptions struct {
	cfg cliConfig
}

type dataOptions struct {
	cfg cliConfig
}

type filesOptions struct {
	cfg cliConfig
}

type jobsOptions struct {
	cfg cliConfig
}

type reportsOptions struct {
	cfg cliConfig
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := newRootCommand(cliIO{
		stdout: os.Stdout,
		stderr: os.Stderr,
		stdin:  os.Stdin,
	})
	cmd.SetArgs(os.Args[1:])

	if err := cmd.ExecuteContext(ctx); err != nil {
		var exitErr exitError
		if errors.As(err, &exitErr) {
			os.Exit(exitErr.code)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type exitError struct {
	code int
}

func (e exitError) Error() string {
	return fmt.Sprintf("exit code %d", e.code)
}
