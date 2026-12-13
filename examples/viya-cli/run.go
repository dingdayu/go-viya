package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/dingdayu/go-viya"
)

func runCASCommand(ioStreams cliIO, opts *casOptions, call func(context.Context, *viya.Client) (any, error)) error {
	return runViyaCommand(ioStreams, opts.cfg, call)
}

func runViyaCommand(ioStreams cliIO, cfg cliConfig, call func(context.Context, *viya.Client) (any, error)) error {
	return runViyaCommandWithConfig(ioStreams, cfg, func(ctx context.Context, client *viya.Client, _ cliConfig) (any, error) {
		return call(ctx, client)
	})
}

func runViyaCommandWithConfig(ioStreams cliIO, cfg cliConfig, call func(context.Context, *viya.Client, cliConfig) (any, error)) error {
	client, ctx, cancel, cfg, err := newConfiguredClient(cfg)
	if err != nil {
		return writeCommandFailure(ioStreams.stdout, cfg.Output, err)
	}
	defer cancel()

	data, err := call(ctx, client, cfg)
	if err != nil {
		return writeCommandFailure(ioStreams.stdout, cfg.Output, err)
	}

	return writeCommandOutput(ioStreams.stdout, cfg.Output, data)
}

func runSAS(ioStreams cliIO, opts *runOptions) error {
	sasCode, err := readCode(opts.code, opts.file, ioStreams.stdin)
	if err != nil {
		return writeFailure(ioStreams.stdout, opts.cfg.Output, runResult{Error: err.Error()})
	}
	if strings.TrimSpace(sasCode) == "" {
		return writeFailure(ioStreams.stdout, opts.cfg.Output, runResult{Error: "SAS code is required; pass --code, --file, or stdin via --file -"})
	}

	client, ctx, cancel, cfg, err := newConfiguredClient(opts.cfg)
	if err != nil {
		return writeFailure(ioStreams.stdout, opts.cfg.Output, runResult{Error: err.Error()})
	}
	defer cancel()

	// finish applies diagnostics/QC, writes the optional artifact bundle with the
	// full log/listing, then renders the result. It is the single exit point once
	// a job may have run, so failed runs still produce an auditable bundle.
	logFetched := false
	finish := func(result runResult) error {
		diagnostics := parseSASDiagnostics(result.Log, opts.includeNotes)
		result.Diagnostics = diagnostics
		if opts.failOnWarning && result.OK {
			if !logFetched {
				result.OK = false
				result.Error = "SAS log is unavailable; cannot evaluate warnings"
			} else {
				for _, diagnostic := range diagnostics {
					if diagnostic.Severity == "warning" {
						result.OK = false
						result.Error = "SAS log contains warnings"
						break
					}
				}
			}
		}
		artifactDir, artifactErr := writeSASArtifacts(opts.artifactDir, "run", sasCode, result, diagnostics)
		if artifactErr != nil {
			result.OK = false
			result.Error = artifactErr.Error()
		}
		result.ArtifactDir = artifactDir
		if !cfg.IncludeOutput {
			result.Log = ""
			result.Listing = ""
		}
		if !result.OK {
			return writeFailure(ioStreams.stdout, cfg.Output, result)
		}
		return writeRunOutput(ioStreams.stdout, cfg.Output, result)
	}

	contextID, contextName := "", ""
	sessionID := cfg.SessionID
	if sessionID == "" {
		contextID, contextName, err = resolveComputeContext(ctx, client, cfg)
		if err != nil {
			return finish(runResult{ContextID: contextID, ContextName: contextName, Error: err.Error()})
		}

		session, err := client.CreateComputeSession(ctx, contextID, viya.CreateComputeSessionRequest{
			Name: fmt.Sprintf("viya-cli-%d", time.Now().Unix()),
		})
		if err != nil {
			return finish(runResult{ContextID: contextID, ContextName: contextName, Error: err.Error()})
		}
		sessionID = session.ID

		if !cfg.KeepSession {
			defer func() {
				cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cleanupCancel()
				_ = client.DeleteComputeSession(cleanupCtx, sessionID)
			}()
		}
	}

	result := runResult{
		ContextID:   contextID,
		ContextName: contextName,
		SessionID:   sessionID,
	}

	job, err := client.CreateComputeJob(ctx, sessionID, viya.CreateComputeJobRequest{
		Code:    splitCodeLines(sasCode),
		Version: 3,
	})
	if err != nil {
		result.Error = err.Error()
		return finish(result)
	}
	result.JobID = job.ID

	state, err := waitComputeJob(ctx, client, sessionID, job.ID, cfg.PollInterval)
	if err != nil {
		result.State = state
		result.Error = err.Error()
		return finish(result)
	}
	result.State = state

	jobInfo, err := client.GetComputeJobInfo(ctx, sessionID, job.ID)
	if err == nil {
		result.JobConditionCode = jobInfo.JobConditionCode
	}

	// Artifacts and the --fail-on-warning QC gate need the full log even when the
	// caller asked to hide output from the JSON response.
	if cfg.IncludeOutput || opts.artifactDir != "" || opts.failOnWarning {
		result.Log, err = client.GetComputeJobLogText(ctx, sessionID, job.ID)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("get log: %v", err))
		} else {
			logFetched = true
		}
		result.Listing, err = client.GetComputeJobListingText(ctx, sessionID, job.ID)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("get listing: %v", err))
		}
	}

	result.OK = state == "completed"
	if !result.OK {
		result.Error = fmt.Sprintf("compute job finished with state %q", state)
	}

	return finish(result)
}

func readCode(code string, file string, stdin io.Reader) (string, error) {
	if code != "" {
		return code, nil
	}
	if file == "" {
		return "", nil
	}
	if file == "-" {
		content, err := io.ReadAll(stdin)
		return string(content), err
	}
	content, err := os.ReadFile(file)
	return string(content), err
}

func splitCodeLines(code string) []string {
	code = strings.ReplaceAll(code, "\r\n", "\n")
	code = strings.ReplaceAll(code, "\r", "\n")
	lines := strings.Split(code, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func resolveComputeContext(ctx context.Context, client *viya.Client, cfg cliConfig) (id string, name string, err error) {
	if cfg.ContextID != "" {
		if cfg.ContextName != "" {
			return cfg.ContextID, cfg.ContextName, nil
		}
		info, err := client.GetComputeContextInfo(ctx, cfg.ContextID)
		if err == nil {
			return cfg.ContextID, info.Name, nil
		}
		return cfg.ContextID, "", nil
	}

	contexts, err := client.GetComputeContexts(ctx)
	if err != nil {
		return "", "", err
	}
	if len(contexts.Items) == 0 {
		return "", "", fmt.Errorf("no compute contexts were returned")
	}
	if cfg.ContextName != "" {
		for _, item := range contexts.Items {
			if item.Name == cfg.ContextName || item.ID == cfg.ContextName {
				return item.ID, item.Name, nil
			}
		}
		return "", "", fmt.Errorf("compute context %q was not found", cfg.ContextName)
	}
	return contexts.Items[0].ID, contexts.Items[0].Name, nil
}

func waitComputeJob(ctx context.Context, client *viya.Client, sessionID string, jobID string, interval time.Duration) (string, error) {
	job, err := client.WaitComputeJobCompleted(ctx, sessionID, jobID, interval)
	if err != nil {
		return job.State, err
	}
	return job.State, nil
}
