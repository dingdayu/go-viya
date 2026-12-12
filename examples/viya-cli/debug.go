package main

import (
	"context"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/dingdayu/go-viya"
	"github.com/spf13/cobra"
)

type debugOptions struct {
	code          string
	file          string
	artifactDir   string
	includeNotes  bool
	failOnWarning bool
	cfg           cliConfig
}

type debugResult struct {
	runResult
	Diagnostics []sasDiagnostic `json:"diagnostics,omitempty"`
	ArtifactDir string          `json:"artifactDir,omitempty"`
}

func newDebugCommand(ioStreams cliIO) *cobra.Command {
	opts := &debugOptions{
		cfg: cliConfig{
			Timeout:       10 * time.Minute,
			PollInterval:  2 * time.Second,
			IncludeOutput: true,
		},
	}

	cmd := &cobra.Command{
		Use:   "debug",
		Short: "Run SAS code and return diagnostics plus auditable artifacts",
		Long: `Run SAS code in Compute and return structured log diagnostics.

With --artifact-dir, the command writes program.sas, log.txt, listing.txt,
result.json, and a manifest with SHA-256 hashes for traceability.`,
		Example: `  viya-cli debug --file program.sas -o json
  viya-cli debug --file program.sas --artifact-dir ./run-001
  viya-cli debug --code "data _null_; put 'check'; run;" --include-notes`,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runDebug(ioStreams, opts)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&opts.code, "code", "", "SAS code to debug")
	flags.StringVar(&opts.file, "file", "", "Path to a .sas file, or - for stdin")
	flags.StringVar(&opts.artifactDir, "artifact-dir", "", "Write program/log/listing/result/manifest artifacts to this directory")
	flags.BoolVar(&opts.includeNotes, "include-notes", false, "Include NOTE lines in diagnostics")
	flags.BoolVar(&opts.failOnWarning, "fail-on-warning", false, "Exit non-zero when the log contains warnings")
	addConfigFlags(flags, &opts.cfg)
	flags.StringVar(&opts.cfg.ContextID, "context-id", "", "Compute context ID")
	flags.StringVar(&opts.cfg.ContextName, "context-name", "", "Compute context name")
	flags.StringVar(&opts.cfg.SessionID, "session-id", "", "Reuse an existing Compute session ID; it is not deleted")
	flags.DurationVar(&opts.cfg.PollInterval, "poll-interval", opts.cfg.PollInterval, "Compute job polling interval")
	flags.BoolVar(&opts.cfg.KeepSession, "keep-session", opts.cfg.KeepSession, "Keep the Compute session after execution")
	flags.BoolVar(&opts.cfg.IncludeOutput, "include-output", opts.cfg.IncludeOutput, "Include full log and listing text in output")

	return cmd
}

func runDebug(ioStreams cliIO, opts *debugOptions) error {
	code, err := readCode(opts.code, opts.file, ioStreams.stdin)
	if err != nil {
		return writeDebugFailure(ioStreams.stdout, opts.cfg.Output, debugResult{runResult: runResult{Error: err.Error()}})
	}
	if strings.TrimSpace(code) == "" {
		return writeDebugFailure(ioStreams.stdout, opts.cfg.Output, debugResult{runResult: runResult{Error: "SAS code is required; pass --code, --file, or stdin via --file -"}})
	}

	client, ctx, cancel, cfg, err := newConfiguredClient(opts.cfg)
	if err != nil {
		return writeDebugFailure(ioStreams.stdout, opts.cfg.Output, debugResult{runResult: runResult{Error: err.Error()}})
	}
	defer cancel()

	contextID, contextName := "", ""
	sessionID := cfg.SessionID
	if sessionID == "" {
		contextID, contextName, err = resolveComputeContext(ctx, client, cfg)
		if err != nil {
			return writeDebugFailure(ioStreams.stdout, cfg.Output, debugResult{runResult: runResult{Error: err.Error()}})
		}

		session, err := client.CreateComputeSession(ctx, contextID, viya.CreateComputeSessionRequest{
			Name: fmt.Sprintf("viya-cli-debug-%d", time.Now().Unix()),
		})
		if err != nil {
			return writeDebugFailure(ioStreams.stdout, cfg.Output, debugResult{runResult: runResult{ContextID: contextID, ContextName: contextName, Error: err.Error()}})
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
		Code:    splitCodeLines(code),
		Version: 3,
	})
	if err != nil {
		result.Error = err.Error()
		return writeDebugFailure(ioStreams.stdout, cfg.Output, debugResult{runResult: result})
	}
	result.JobID = job.ID

	jobInfo, waitErr := client.WaitComputeJobCompleted(ctx, sessionID, job.ID, cfg.PollInterval)
	result.State = jobInfo.State
	result.JobConditionCode = jobInfo.JobConditionCode

	logText, logErr := client.GetComputeJobLogText(ctx, sessionID, job.ID)
	if logErr != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("get log: %v", logErr))
	}
	listing, listingErr := client.GetComputeJobListingText(ctx, sessionID, job.ID)
	if listingErr != nil {
		result.Warnings = append(result.Warnings, fmt.Sprintf("get listing: %v", listingErr))
	}
	result.Log = logText
	result.Listing = listing

	diagnostics := parseSASDiagnostics(logText, opts.includeNotes)
	if waitErr != nil {
		result.Error = waitErr.Error()
	} else if result.State != "completed" {
		result.Error = fmt.Sprintf("compute job finished with state %q", result.State)
	}
	if opts.failOnWarning {
		for _, diagnostic := range diagnostics {
			if diagnostic.Severity == "warning" {
				result.Error = "SAS log contains warnings"
				break
			}
		}
		if logErr != nil {
			result.Error = fmt.Sprintf("SAS log unavailable; cannot evaluate warnings: %v", logErr)
		}
	}
	result.OK = result.Error == ""

	artifactDir, artifactErr := writeSASArtifacts(opts.artifactDir, code, result, diagnostics)
	if artifactErr != nil {
		result.OK = false
		result.Error = artifactErr.Error()
	}
	if !cfg.IncludeOutput {
		result.Log = ""
		result.Listing = ""
	}

	output := debugResult{
		runResult:   result,
		Diagnostics: diagnostics,
		ArtifactDir: artifactDir,
	}
	if err := writeDebugOutput(ioStreams.stdout, cfg.Output, output); err != nil {
		return err
	}
	if !result.OK {
		return exitError{code: 1}
	}
	return nil
}

func writeDebugFailure(w io.Writer, output string, result debugResult) error {
	if err := writeDebugOutput(w, output, result); err != nil {
		return err
	}
	return exitError{code: 1}
}

func writeDebugOutput(w io.Writer, format string, result debugResult) error {
	format, err := normalizeOutput(format)
	if err != nil {
		return err
	}
	if format == "json" {
		return writeJSON(w, result)
	}

	if result.Error != "" {
		_, _ = fmt.Fprintf(w, "error: %s\n", result.Error)
	}
	for _, warning := range result.Warnings {
		_, _ = fmt.Fprintf(w, "warning: %s\n", warning)
	}
	if result.ContextID != "" {
		_, _ = fmt.Fprintf(w, "context: %s (%s)\n", result.ContextName, result.ContextID)
	}
	if result.SessionID != "" {
		_, _ = fmt.Fprintf(w, "session: %s\n", result.SessionID)
	}
	if result.JobID != "" {
		_, _ = fmt.Fprintf(w, "job: %s\n", result.JobID)
	}
	if result.State != "" {
		_, _ = fmt.Fprintf(w, "state: %s\n", result.State)
	}
	if result.JobConditionCode != 0 {
		_, _ = fmt.Fprintf(w, "condition code: %d\n", result.JobConditionCode)
	}
	for _, diagnostic := range result.Diagnostics {
		_, _ = fmt.Fprintf(w, "%s:%d: %s\n", diagnostic.Severity, diagnostic.Line, diagnostic.Message)
	}
	if result.ArtifactDir != "" {
		_, _ = fmt.Fprintf(w, "artifacts: %s\n", result.ArtifactDir)
	}
	if result.Log != "" {
		_, _ = fmt.Fprintf(w, "\n%s", result.Log)
		if !strings.HasSuffix(result.Log, "\n") {
			_, _ = fmt.Fprintln(w)
		}
	}
	if result.Listing != "" {
		_, _ = fmt.Fprintf(w, "\n%s", result.Listing)
		if !strings.HasSuffix(result.Listing, "\n") {
			_, _ = fmt.Fprintln(w)
		}
	}
	return nil
}
