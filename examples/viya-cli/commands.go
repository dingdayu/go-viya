package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/dingdayu/go-viya"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func newRootCommand(ioStreams cliIO) *cobra.Command {
	cmd := &cobra.Command{
		Use:           "viya-cli",
		Short:         "Run SAS clinical programs and collect Viya evidence",
		SilenceUsage:  true,
		SilenceErrors: true,
		Long: `viya-cli runs SAS programs on SAS Viya for clinical statistical programming.

It supports Compute execution, local workflow plans, deployed Studio flow
requests, Batch ODS delivery, and approved Visual Analytics dashboards. Results
separate execution, QC, evidence, and deliverables.

Authentication comes from flags, environment variables, or a read-only official
sas-viya profile cache (~/.sas). Run "viya-cli auth status" to inspect the
selected profile, endpoint, context, and token expiry without changing anything.`,
	}
	cmd.SetOut(ioStreams.stdout)
	cmd.SetErr(ioStreams.stderr)
	cmd.Version = version
	cmd.SetVersionTemplate("viya-cli {{.Version}}\n")
	cmd.AddCommand(newVersionCommand(ioStreams))
	cmd.AddCommand(newRunCommand(ioStreams))
	cmd.AddCommand(newAuthCommand(ioStreams))
	cmd.AddCommand(newComputeCommand(ioStreams))
	cmd.AddCommand(newCASCommand(ioStreams))
	cmd.AddCommand(newDataCommand(ioStreams))
	cmd.AddCommand(newFilesCommand(ioStreams))
	cmd.AddCommand(newJobsCommand(ioStreams))
	cmd.AddCommand(newBatchCommand(ioStreams))
	cmd.AddCommand(newSessionCommand(ioStreams))
	cmd.AddCommand(newReportsCommand(ioStreams))
	cmd.AddCommand(newStudioCommand(ioStreams))
	cmd.AddCommand(newSkillsCommand(ioStreams))
	cmd.AddCommand(newWorkflowCommand(ioStreams))
	return cmd
}

func newRunCommand(ioStreams cliIO) *cobra.Command {
	opts := &runOptions{
		cfg: cliConfig{
			Timeout:       5 * time.Minute,
			PollInterval:  2 * time.Second,
			IncludeOutput: true,
		},
	}

	cmd := &cobra.Command{
		Use:   "run",
		Short: "Execute SAS code in a Compute session and return diagnostics",
		Example: `  viya-cli run --code "data _null_; put 'hello'; run;"
  viya-cli run --file program.sas
  viya-cli run --file - < program.sas
  viya-cli run --file program.sas --artifact-dir ./artifacts/run-001
  viya-cli run --file program.sas --qc strict -o json`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.cfg = configFromCommand(cmd, opts.cfg)
			return runSAS(cmd.Context(), ioStreams, opts)
		},
	}

	flags := cmd.Flags()
	flags.StringVar(&opts.code, "code", "", "SAS code to execute")
	flags.StringVar(&opts.file, "file", "", "Path to a .sas file to execute, or - for stdin")
	flags.StringVar(&opts.artifactDir, "artifact-dir", "", "Create a new run directory and write program/log/listing/result/manifest evidence")
	flags.BoolVar(&opts.includeNotes, "include-notes", false, "Include NOTE lines in diagnostics")
	flags.BoolVar(&opts.failOnWarning, "fail-on-warning", false, "Deprecated alias for --qc warnings")
	flags.StringVar(&opts.qcPolicy, "qc", "", "QC gate: off, errors (default), warnings, or strict")
	flags.BoolVar(&opts.printLog, "print-log", false, "Print full log/listing in text output (JSON still follows --include-output)")
	addConfigFlags(flags, &opts.cfg)
	flags.Var(&trackedString{target: &opts.cfg.ContextID, set: &opts.cfg.ContextIDSet}, "context-id", "Compute context ID")
	flags.Var(&trackedString{target: &opts.cfg.ContextName, set: &opts.cfg.ContextNameSet}, "context-name", "Compute context name")
	flags.StringVar(&opts.cfg.SessionID, "session-id", "", "Reuse an existing Compute session ID; it is not deleted")
	flags.DurationVar(&opts.cfg.PollInterval, "poll-interval", opts.cfg.PollInterval, "Compute job polling interval")
	flags.BoolVar(&opts.cfg.KeepSession, "keep-session", opts.cfg.KeepSession, "Keep the Compute session after execution")
	flags.BoolVar(&opts.cfg.IncludeOutput, "include-output", opts.cfg.IncludeOutput, "Include log and listing text in JSON output")

	return cmd
}

func newCASCommand(ioStreams cliIO) *cobra.Command {
	opts := &casOptions{
		cfg: cliConfig{
			Timeout: 5 * time.Minute,
		},
	}

	cmd := &cobra.Command{
		Use:   "cas",
		Short: "Discover CAS servers, libraries, tables, columns, and rows",
	}
	addConfigFlags(cmd.PersistentFlags(), &opts.cfg)

	cmd.AddCommand(newCASServersCommand(ioStreams, opts))
	cmd.AddCommand(newCASLibsCommand(ioStreams, opts))
	cmd.AddCommand(newCASTablesCommand(ioStreams, opts))
	cmd.AddCommand(newCASTableInfoCommand(ioStreams, opts))
	cmd.AddCommand(newCASColumnsCommand(ioStreams, opts))
	cmd.AddCommand(newCASRowsCommand(ioStreams, opts))
	return cmd
}

func newCASServersCommand(ioStreams cliIO, opts *casOptions) *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "servers",
		Short: "List CAS servers",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runCASCommand(ioStreams, opts, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetCASServers(ctx, viya.ListOptions{Limit: limit})
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum servers to return")
	return cmd
}

func newCASLibsCommand(ioStreams cliIO, opts *casOptions) *cobra.Command {
	var server string
	var limit int
	cmd := &cobra.Command{
		Use:   "caslibs",
		Short: "List CAS libraries on a CAS server",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("server", server); err != nil {
				return writeCASFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runCASCommand(ioStreams, opts, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetCASLibs(ctx, server, viya.ListOptions{Limit: limit})
			})
		},
	}
	cmd.Flags().StringVar(&server, "server", "", "CAS server name or ID")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum caslibs to return")
	return cmd
}

func newCASTablesCommand(ioStreams cliIO, opts *casOptions) *cobra.Command {
	var server string
	var caslib string
	var limit int
	cmd := &cobra.Command{
		Use:   "tables",
		Short: "List tables in a CAS library",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("server", server); err != nil {
				return writeCASFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			if err := requireFlag("caslib", caslib); err != nil {
				return writeCASFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runCASCommand(ioStreams, opts, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetCASTables(ctx, server, caslib, viya.ListOptions{Limit: limit})
			})
		},
	}
	cmd.Flags().StringVar(&server, "server", "", "CAS server name or ID")
	cmd.Flags().StringVar(&caslib, "caslib", "", "CAS library name")
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum tables to return")
	return cmd
}

func newCASTableInfoCommand(ioStreams cliIO, opts *casOptions) *cobra.Command {
	var table casTableFlags
	cmd := &cobra.Command{
		Use:   "table-info",
		Short: "Get metadata for a CAS table",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := table.require(); err != nil {
				return writeCASFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runCASCommand(ioStreams, opts, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetCASTableInfo(ctx, table.server, table.caslib, table.table)
			})
		},
	}
	table.addFlags(cmd.Flags())
	return cmd
}

func newCASColumnsCommand(ioStreams cliIO, opts *casOptions) *cobra.Command {
	var table casTableFlags
	var limit int
	cmd := &cobra.Command{
		Use:   "columns",
		Short: "List columns for a CAS table",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := table.require(); err != nil {
				return writeCASFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runCASCommand(ioStreams, opts, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetCASTableColumns(ctx, table.server, table.caslib, table.table, viya.ListOptions{Limit: limit})
			})
		},
	}
	table.addFlags(cmd.Flags())
	cmd.Flags().IntVar(&limit, "limit", 200, "Maximum columns to return")
	return cmd
}

func newCASRowsCommand(ioStreams cliIO, opts *casOptions) *cobra.Command {
	var table casTableFlags
	var start int
	var limit int
	cmd := &cobra.Command{
		Use:   "rows",
		Short: "Fetch sample rows from a CAS table",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := table.require(); err != nil {
				return writeCASFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runCASCommand(ioStreams, opts, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetCASTableRows(ctx, table.server, table.caslib, table.table, viya.ListOptions{Start: start, Limit: limit})
			})
		},
	}
	table.addFlags(cmd.Flags())
	cmd.Flags().IntVar(&start, "start", 0, "Row offset")
	cmd.Flags().IntVar(&limit, "limit", 100, "Maximum rows to return")
	return cmd
}

func newDataCommand(ioStreams cliIO) *cobra.Command {
	opts := &dataOptions{cfg: cliConfig{Timeout: 5 * time.Minute}}
	cmd := &cobra.Command{
		Use:   "data",
		Short: "Upload and promote CAS data",
	}
	addConfigFlags(cmd.PersistentFlags(), &opts.cfg)
	cmd.AddCommand(newDataUploadCSVCommand(ioStreams, opts))
	cmd.AddCommand(newDataPromoteCommand(ioStreams, opts))
	return cmd
}

func newDataUploadCSVCommand(ioStreams cliIO, opts *dataOptions) *cobra.Command {
	var table casTableFlags
	var file string
	cmd := &cobra.Command{
		Use:   "upload-csv",
		Short: "Upload CSV data into a CAS table",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := table.require(); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			if err := requireFlag("file", file); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			content, err := readInputFile(file, ioStreams.stdin)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.UploadCSVToCASTable(ctx, table.server, table.caslib, table.table, content)
			})
		},
	}
	table.addFlags(cmd.Flags())
	cmd.Flags().StringVar(&file, "file", "", "Path to a CSV file to upload, or - for stdin")
	return cmd
}

func newDataPromoteCommand(ioStreams cliIO, opts *dataOptions) *cobra.Command {
	var table casTableFlags
	cmd := &cobra.Command{
		Use:   "promote",
		Short: "Promote a CAS table to global scope",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := table.require(); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.PromoteCASTable(ctx, table.server, table.caslib, table.table)
			})
		},
	}
	table.addFlags(cmd.Flags())
	return cmd
}

func newFilesCommand(ioStreams cliIO) *cobra.Command {
	opts := &filesOptions{cfg: cliConfig{Timeout: 5 * time.Minute}}
	cmd := &cobra.Command{
		Use:   "files",
		Short: "List, upload, and download Viya Files Service files",
	}
	addConfigFlags(cmd.PersistentFlags(), &opts.cfg)
	cmd.AddCommand(newFilesListCommand(ioStreams, opts))
	cmd.AddCommand(newFilesUploadCommand(ioStreams, opts))
	cmd.AddCommand(newFilesDownloadCommand(ioStreams, opts))
	return cmd
}

func newFilesListCommand(ioStreams cliIO, opts *filesOptions) *cobra.Command {
	var limit int
	var filterName string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List Viya Files Service files",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetFiles(ctx, viya.FileListOptions{Limit: limit, FilterName: filterName})
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum files to return")
	cmd.Flags().StringVar(&filterName, "filter-name", "", "Optional file name substring filter")
	return cmd
}

func newFilesUploadCommand(ioStreams cliIO, opts *filesOptions) *cobra.Command {
	var name string
	var file string
	var contentType string
	cmd := &cobra.Command{
		Use:   "upload",
		Short: "Upload a file to the Viya Files Service",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("name", name); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			if err := requireFlag("file", file); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			content, err := readInputFile(file, ioStreams.stdin)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.UploadFile(ctx, name, contentType, content)
			})
		},
	}
	cmd.Flags().StringVar(&name, "name", "", "Name for the uploaded file")
	cmd.Flags().StringVar(&file, "file", "", "Path to a file to upload, or - for stdin")
	cmd.Flags().StringVar(&contentType, "content-type", "text/plain", "MIME type for the uploaded file")
	return cmd
}

func newFilesDownloadCommand(ioStreams cliIO, opts *filesOptions) *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "download",
		Short: "Download a Viya Files Service file",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("id", id); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.DownloadFile(ctx, id)
			})
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "File ID to download")
	return cmd
}

type jobSubmitResult struct {
	viya.JobExecutionJob
	Accepted      bool   `json:"accepted"`
	Status        string `json:"status"`
	SchemaVersion int    `json:"schemaVersion"`
}

func isTerminalJobExecutionState(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "completed", "failed", "canceled", "cancelled", "timedout", "timed_out":
		return true
	default:
		return false
	}
}

func classifyJobExecutionState(state string) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "completed":
		return statusSucceeded
	case "failed":
		return statusFailed
	case "canceled", "cancelled":
		return statusCanceled
	case "timedout", "timed_out":
		return statusTimedOut
	default:
		return statusUnknown
	}
}

func newJobsCommand(ioStreams cliIO) *cobra.Command {
	opts := &jobsOptions{cfg: cliConfig{Timeout: 5 * time.Minute}}
	cmd := &cobra.Command{
		Use:   "jobs",
		Short: "Submit and inspect Job Execution service jobs",
	}
	addConfigFlags(cmd.PersistentFlags(), &opts.cfg)
	cmd.AddCommand(newJobsSubmitCommand(ioStreams, opts))
	cmd.AddCommand(newJobsExecuteCommand(ioStreams, opts))
	cmd.AddCommand(newJobsRequestsCommand(ioStreams, opts))
	cmd.AddCommand(newJobsRequestCommand(ioStreams, opts))
	cmd.AddCommand(newJobsListCommand(ioStreams, opts))
	cmd.AddCommand(newJobsStatusCommand(ioStreams, opts))
	cmd.AddCommand(newJobsCancelCommand(ioStreams, opts))
	cmd.AddCommand(newJobsLogCommand(ioStreams, opts))
	return cmd
}

func newJobsSubmitCommand(ioStreams cliIO, opts *jobsOptions) *cobra.Command {
	var code string
	var file string
	var name string
	cmd := &cobra.Command{
		Use:   "submit",
		Short: "Submit SAS code as a Job Execution job",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := validateCodeSource(code, file); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			sasCode, err := readCode(code, file, ioStreams.stdin)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			if strings.TrimSpace(sasCode) == "" {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, fmt.Errorf("SAS code is required; pass --code, --file, or stdin via --file -"))
			}
			return runViyaCommandWithConfig(cmd.Context(), ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client, cfg cliConfig) (any, error) {
				job, err := client.SubmitJobExecutionCode(ctx, viya.SubmitJobExecutionCodeRequest{
					Name:        name,
					Code:        sasCode,
					ContextName: cfg.ContextName,
				})
				if err != nil {
					return nil, err
				}
				status := statusAccepted
				if isTerminalJobExecutionState(job.State) {
					status = classifyJobExecutionState(job.State)
				}
				return jobSubmitResult{JobExecutionJob: job, Accepted: status == statusAccepted, Status: status, SchemaVersion: cliResultSchemaVersion}, nil
			})
		},
	}
	cmd.Flags().StringVar(&code, "code", "", "SAS code to submit")
	cmd.Flags().StringVar(&file, "file", "", "Path to a .sas file to submit, or - for stdin")
	cmd.Flags().StringVar(&name, "name", "", "Job name")
	cmd.Flags().StringVar(&opts.cfg.ContextName, "context-name", "", "Compute context name")
	return cmd
}

func newJobsListCommand(ioStreams cliIO, opts *jobsOptions) *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List Job Execution jobs",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetJobExecutionJobs(ctx, viya.ListOptions{Limit: limit})
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum jobs to return")
	return cmd
}

func newJobsStatusCommand(ioStreams cliIO, opts *jobsOptions) *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Get Job Execution job status",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("id", id); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetJobExecutionJob(ctx, id)
			})
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "Job ID")
	return cmd
}

func newJobsCancelCommand(ioStreams cliIO, opts *jobsOptions) *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "cancel",
		Short: "Cancel a Job Execution job by updating its state",
		Long: `Update a Job Execution job to canceled through the documented state operation.

A DELETE on the job removes the job record; it is not cancellation and is not
used here. Local cancellation of a waiting client does not prove the remote job
stopped.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("id", id); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				if err := client.CancelJobExecutionJob(ctx, id); err != nil {
					return nil, err
				}
				return fmt.Sprintf("Job %s state update requested (canceled).", id), nil
			})
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "Job ID")
	return cmd
}

type jobLogResult struct {
	OK        bool   `json:"ok"`
	JobID     string `json:"jobId"`
	State     string `json:"state,omitempty"`
	Available bool   `json:"available"`
	Location  string `json:"logLocation,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Log       string `json:"log,omitempty"`
	Error     string `json:"error,omitempty"`
}

func newJobsLogCommand(ioStreams cliIO, opts *jobsOptions) *cobra.Command {
	var id string
	var out string
	cmd := &cobra.Command{
		Use:   "log",
		Short: "Retrieve a Job Execution job log",
		Long: `Retrieve the log through the job's logLocation member.

Permission failures, a log that the provider has not produced yet, and a log
that is no longer available are reported separately instead of being rendered
as an empty log. Raw text is written by default; --out writes the same content
to a file.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("id", id); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			client, ctx, cancel, cfg, err := newConfiguredClient(opts.cfg)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, cfg.Output, err)
			}
			defer cancel()
			info, err := client.GetJobExecutionJobLogInfo(ctx, id)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, cfg.Output, err)
			}
			if out != "" {
				if !info.Available {
					return writeCommandFailure(ioStreams.stdout, cfg.Output, fmt.Errorf("job %s log is not available: %s", id, info.Reason))
				}
				if err := os.WriteFile(out, []byte(info.Content), 0o600); err != nil {
					return writeCommandFailure(ioStreams.stdout, cfg.Output, err)
				}
			}
			result := jobLogResult{OK: info.Available, JobID: id, State: info.State, Available: info.Available, Location: info.Location, Reason: info.Reason, Log: info.Content}
			if cfg.Output == "json" {
				if err := writeCommandOutput(ioStreams.stdout, cfg.Output, result); err != nil {
					return err
				}
				if !info.Available {
					return exitError{code: 1}
				}
				return nil
			}
			if !info.Available {
				_, writeErr := fmt.Fprintf(ioStreams.stdout, "log unavailable: %s\n", info.Reason)
				if writeErr != nil {
					return writeErr
				}
				return exitError{code: 1}
			}
			if out == "" {
				_, writeErr := fmt.Fprint(ioStreams.stdout, info.Content)
				if writeErr == nil && !strings.HasSuffix(info.Content, "\n") {
					_, writeErr = fmt.Fprintln(ioStreams.stdout)
				}
				return writeErr
			}
			_, writeErr := fmt.Fprintf(ioStreams.stdout, "wrote job %s log to %s\n", id, out)
			return writeErr
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "Job ID")
	cmd.Flags().StringVar(&out, "out", "", "Write the log to this file instead of printing it")
	return cmd
}

type jobExecutionActionResult struct {
	SchemaVersion       int             `json:"schemaVersion"`
	OK                  bool            `json:"ok"`
	RunID               string          `json:"runId,omitempty"`
	RequestID           string          `json:"requestId"`
	RequestName         string          `json:"requestName,omitempty"`
	RequestVersion      int             `json:"requestVersion,omitempty"`
	RequestModifiedTime string          `json:"requestModifiedTime,omitempty"`
	JobID               string          `json:"jobId,omitempty"`
	State               string          `json:"state,omitempty"`
	Status              string          `json:"status,omitempty"`
	Diagnostics         []sasDiagnostic `json:"diagnostics,omitempty"`
	QC                  qcSummary       `json:"qc"`
	Evidence            evidenceBundle  `json:"evidence"`
	ArtifactDir         string          `json:"artifactDir,omitempty"`
	ArtifactError       string          `json:"artifactError,omitempty"`
	ErrorCode           string          `json:"errorCode,omitempty"`
	Phase               string          `json:"phase,omitempty"`
	Resume              *resumeInfo     `json:"resume,omitempty"`
	Warnings            []string        `json:"warnings,omitempty"`
	Error               string          `json:"error,omitempty"`
}

func newJobsExecuteCommand(ioStreams cliIO, opts *jobsOptions) *cobra.Command {
	var requestID string
	var wait bool
	var artifactDir string
	var qcPolicy string
	cmd := &cobra.Command{
		Use:   "execute",
		Short: "Run an already deployed Job Execution request (for example a Studio flow)",
		Long: `Submit the persisted job request identified by --request-id.

This is the deployed-job path: it uses the official createJobRequestJob
operation and does not submit inline code, replace the request, or redeploy a
Studio .flw. Editing a flow in Studio requires redeploying it before this
command can run the new version.`,
		Example: `  viya-cli jobs execute --request-id 8f14e45f -o json
  viya-cli jobs execute --request-id 8f14e45f --artifact-dir ./artifacts/flow-001`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("request-id", requestID); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			policy, err := normalizeQCPolicy(qcPolicy, false)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			artifact, err := prepareArtifactDir(artifactDir)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			if artifact != nil {
				defer artifact.Close()
				artifactDir = artifact.Dir
			}
			client, ctx, cancel, cfg, err := newConfiguredClientContext(cmd.Context(), opts.cfg)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, cfg.Output, err)
			}
			defer cancel()

			request, err := client.GetJobExecutionRequest(ctx, requestID)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, cfg.Output, err)
			}
			result := jobExecutionActionResult{
				SchemaVersion:       cliResultSchemaVersion,
				RunID:               artifactRunID(artifact),
				RequestID:           request.ID,
				RequestName:         request.Name,
				RequestVersion:      request.Version,
				RequestModifiedTime: formatOptionalTime(request.ModifiedTimeStamp),
				QC:                  qcSummary{Policy: policy, Status: qcNotRun},
				Evidence:            evidenceBundle{Log: newEvidencePart(evidenceNotRequested), Listing: newEvidencePart(evidenceNotRequested)},
				ArtifactDir:         artifactDir,
			}
			if result.RequestID == "" {
				result.RequestID = requestID
			}
			job, err := client.SubmitJobExecutionRequest(ctx, requestID)
			if err != nil {
				result.Error = err.Error()
				result.ErrorCode = "submit.failed"
				result.Phase = "submit"
				return writeJobActionResult(ioStreams, cfg.Output, result)
			}
			result.JobID = job.ID
			result.State = job.State
			result.Resume = &resumeInfo{JobRequestID: requestID, JobID: job.ID}
			if wait {
				finalJob, waitErr := client.WaitJobExecutionJob(ctx, job.ID, cfg.PollInterval)
				result.State = finalJob.State
				if waitErr != nil {
					result.Warnings = append(result.Warnings, "wait: "+waitErr.Error())
				}
			} else if !isTerminalJobExecutionState(result.State) {
				result.OK = true
				result.Status = statusAccepted
				result.QC = qcSummary{Policy: policy, Status: qcNotRun}
				if artifact != nil {
					dir, artifactErr := writeJobExecutionArtifacts(artifact.Dir, request, result, viya.JobExecutionLogInfo{})
					if artifactErr == nil {
						result.ArtifactDir = dir
					} else {
						result.ArtifactError = artifactErr.Error()
					}
				}
				return writeJobActionResult(ioStreams, cfg.Output, result)
			}
			info, infoErr := client.GetJobExecutionJob(ctx, job.ID)
			if infoErr == nil {
				result.State = info.State
			}
			if infoErr != nil {
				result.Warnings = append(result.Warnings, "get job: "+infoErr.Error())
			}
			logInfo, logErr := client.GetJobExecutionJobLogInfo(context.WithoutCancel(ctx), job.ID)
			if logErr != nil {
				result.Warnings = append(result.Warnings, "get log: "+logErr.Error())
				result.Evidence.Log = newEvidencePart(evidenceMissing)
				result.Evidence.Log.Error = logErr.Error()
			} else if logInfo.Available {
				result.Evidence.Log = evidenceTextPart(logInfo.Content, evidenceComplete, "job-logLocation")
			} else {
				result.Evidence.Log = newEvidencePart(evidenceMissing)
				result.Evidence.Log.Error = logInfo.Reason
				result.Warnings = append(result.Warnings, "job log unavailable: "+logInfo.Reason)
			}
			result.Diagnostics = parseSASDiagnostics(logInfo.Content, false)
			result.Status = classifyComputeStatus(result.State, result.Diagnostics, result.Evidence.Log)
			result.QC = evaluateQC(policy, result.Diagnostics, result.Evidence.Log)
			result.OK = statusOK(result.Status, result.QC)
			if !result.OK {
				result.ErrorCode = "execute.failed"
				result.Phase = "execute"
				result.Error = fmt.Sprintf("deployed job request %s finished with state %q (QC %s)", requestID, result.State, result.QC.Status)
			}
			if artifact != nil {
				dir, artifactErr := writeJobExecutionArtifacts(artifact.Dir, request, result, logInfo)
				if artifactErr != nil {
					result.ArtifactError = artifactErr.Error()
					result.OK = false
					result.ErrorCode = "artifact.failed"
					result.Phase = "artifacts"
					result.Error = result.Error + "; artifacts: " + artifactErr.Error()
				} else {
					result.ArtifactDir = dir
				}
			}
			return writeJobActionResult(ioStreams, cfg.Output, result)
		},
	}
	cmd.Flags().StringVar(&requestID, "request-id", "", "Persisted Job Execution request ID (not a job name)")
	cmd.Flags().BoolVar(&wait, "wait", true, "Wait for the job to reach a terminal state")
	cmd.Flags().StringVar(&artifactDir, "artifact-dir", "", "Create a new run directory for the request, job log, result, and manifest")
	cmd.Flags().StringVar(&qcPolicy, "qc", "", "QC gate: off, errors (default), warnings, or strict")
	cmd.Flags().DurationVar(&opts.cfg.PollInterval, "poll-interval", opts.cfg.PollInterval, "Job polling interval")
	return cmd
}

func newJobsRequestsCommand(ioStreams cliIO, opts *jobsOptions) *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "requests",
		Short: "List persisted Job Execution requests visible to the caller",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetJobExecutionRequests(ctx, viya.ListOptions{Limit: limit})
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum requests to return")
	return cmd
}

func newJobsRequestCommand(ioStreams cliIO, opts *jobsOptions) *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "request",
		Short: "Get one persisted Job Execution request",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("id", id); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetJobExecutionRequest(ctx, id)
			})
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "Persisted request ID")
	return cmd
}

func writeJobActionResult(ioStreams cliIO, output string, result jobExecutionActionResult) error {
	output, err := normalizeOutput(output)
	if err != nil {
		return err
	}
	if output == "json" {
		if err := writeJSON(ioStreams.stdout, result); err != nil {
			return err
		}
	} else {
		w := ioStreams.stdout
		if result.Error != "" {
			fmt.Fprintf(w, "error: %s\n", result.Error)
		}
		fmt.Fprintf(w, "request: %s", result.RequestID)
		if result.RequestVersion > 0 {
			fmt.Fprintf(w, " (version %d)", result.RequestVersion)
		}
		fmt.Fprintln(w)
		if result.RequestModifiedTime != "" {
			fmt.Fprintf(w, "request modified: %s\n", result.RequestModifiedTime)
		}
		if result.Status != "" {
			fmt.Fprintf(w, "status: %s\n", result.Status)
		}
		if result.QC.Status != "" {
			fmt.Fprintf(w, "qc: %s\n", result.QC.Status)
		}
		if result.JobID != "" {
			fmt.Fprintf(w, "job: %s\n", result.JobID)
		}
		if result.ArtifactDir != "" {
			fmt.Fprintf(w, "artifacts: %s\n", result.ArtifactDir)
		}
		for _, warning := range result.Warnings {
			fmt.Fprintf(w, "warning: %s\n", warning)
		}
	}
	if result.OK {
		return nil
	}
	return exitError{code: exitCodeFor(result.Phase)}
}

func formatOptionalTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func readInputFile(path string, stdin io.Reader) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

func addConfigFlags(flags *pflag.FlagSet, cfg *cliConfig) {
	flags.Var(&trackedString{target: &cfg.BaseURL, set: &cfg.BaseURLSet}, "base-url", "SAS Viya base URL")
	flags.Var(&trackedString{target: &cfg.ClientID}, "client-id", "OAuth client ID")
	flags.Var(&trackedString{target: &cfg.ClientSecret, set: &cfg.ClientSecretSet}, "client-secret", "OAuth client secret")
	flags.Var(&trackedString{target: &cfg.Username, set: &cfg.UsernameSet}, "username", "SAS username for the deployment-dependent password grant")
	flags.Var(&trackedString{target: &cfg.Password, set: &cfg.PasswordSet}, "password", "SAS password for the deployment-dependent password grant")
	flags.Var(&trackedString{target: &cfg.AccessToken, set: &cfg.AccessTokenSet}, "access-token", "Explicit bearer access token")
	flags.Var(&trackedString{target: &cfg.Profile, set: &cfg.ProfileSet}, "profile", "Official sas-viya profile name")
	flags.Var(&trackedString{target: &cfg.SASConfigDir, set: &cfg.SASConfigDirSet}, "sas-config-dir", "Directory containing the official config.json and credentials.json")
	flags.Var(&trackedString{target: &cfg.CAFile, set: &cfg.CAFileSet}, "ca-cert", "PEM CA bundle for an enterprise TLS endpoint (TLS verification stays enabled)")
	flags.BoolVar(&cfg.DisableOfficialCache, "no-official-cache", false, "Do not read the official sas-viya profile cache")
	flags.DurationVar(&cfg.Timeout, "timeout", cfg.Timeout, "Maximum time to wait for SAS Viya API calls")
	flags.StringVarP(&cfg.Output, "output", "o", "text", "Output format: text or json")
}

type casTableFlags struct {
	server string
	caslib string
	table  string
}

func (f *casTableFlags) addFlags(flags *pflag.FlagSet) {
	flags.StringVar(&f.server, "server", "", "CAS server name or ID")
	flags.StringVar(&f.caslib, "caslib", "", "CAS library name")
	flags.StringVar(&f.table, "table", "", "CAS table name")
}

func (f casTableFlags) require() error {
	if err := requireFlag("server", f.server); err != nil {
		return err
	}
	if err := requireFlag("caslib", f.caslib); err != nil {
		return err
	}
	return requireFlag("table", f.table)
}

func newReportsCommand(ioStreams cliIO) *cobra.Command {
	opts := &reportsOptions{cfg: cliConfig{Timeout: 5 * time.Minute}}
	cmd := &cobra.Command{
		Use:   "reports",
		Short: "List and inspect Visual Analytics reports",
	}
	addConfigFlags(cmd.PersistentFlags(), &opts.cfg)
	cmd.AddCommand(newReportsListCommand(ioStreams, opts))
	cmd.AddCommand(newReportsGetCommand(ioStreams, opts))
	newReportsVACommands(cmd, ioStreams, opts)
	return cmd
}

func newReportsListCommand(ioStreams cliIO, opts *reportsOptions) *cobra.Command {
	var limit int
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List Visual Analytics reports",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.Reports.List(ctx, viya.ListOptions{Limit: limit})
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 20, "Maximum reports to return")
	return cmd
}

func newReportsGetCommand(ioStreams cliIO, opts *reportsOptions) *cobra.Command {
	var reportID string
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Get report metadata and definition",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("id", reportID); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.Reports.Get(ctx, reportID)
			})
		},
	}
	cmd.Flags().StringVar(&reportID, "id", "", "Report ID")
	return cmd
}
