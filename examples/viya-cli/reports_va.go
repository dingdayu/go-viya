package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/dingdayu/go-viya"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

const reportSpecVersion = 1

// reportSpec is a deliberately small declarative description of a Visual
// Analytics dashboard. It is not a complete report format and cannot express
// arbitrary SAS report definitions.
type reportSpec struct {
	Version          int                `json:"version" yaml:"version"`
	TemplateReportID string             `json:"templateReportId,omitempty" yaml:"templateReportId,omitempty"`
	TargetFolder     string             `json:"targetFolder,omitempty" yaml:"targetFolder,omitempty"`
	Name             string             `json:"name" yaml:"name"`
	DataSource       *reportDataSource  `json:"dataSource,omitempty" yaml:"dataSource,omitempty"`
	Parameters       map[string]string  `json:"parameters,omitempty" yaml:"parameters,omitempty"`
	Pages            []reportPageSpec   `json:"pages,omitempty" yaml:"pages,omitempty"`
	Objects          []reportObjectSpec `json:"objects,omitempty" yaml:"objects,omitempty"`
}

type reportDataSource struct {
	Server  string `json:"server" yaml:"server"`
	Library string `json:"library" yaml:"library"`
	Table   string `json:"table" yaml:"table"`
}

type reportPageSpec struct {
	Name     string `json:"name" yaml:"name"`
	Position string `json:"position,omitempty" yaml:"position,omitempty"`
}

type reportObjectSpec struct {
	Type       string         `json:"type" yaml:"type"`
	Name       string         `json:"name,omitempty" yaml:"name,omitempty"`
	Label      string         `json:"label,omitempty" yaml:"label,omitempty"`
	Page       string         `json:"page,omitempty" yaml:"page,omitempty"`
	DataSource string         `json:"dataSource,omitempty" yaml:"dataSource,omitempty"`
	DataRoles  map[string]any `json:"dataRoles,omitempty" yaml:"dataRoles,omitempty"`
}

type reportPlanResult struct {
	SchemaVersion    int                `json:"schemaVersion"`
	OK               bool               `json:"ok"`
	Mode             string             `json:"mode,omitempty"`
	TemplateReportID string             `json:"templateReportId,omitempty"`
	TargetFolder     string             `json:"targetFolder,omitempty"`
	Name             string             `json:"name,omitempty"`
	DataSource       *reportDataSource  `json:"dataSource,omitempty"`
	Parameters       map[string]string  `json:"parameters,omitempty"`
	Pages            []reportPageSpec   `json:"pages,omitempty"`
	Objects          []reportObjectSpec `json:"objects,omitempty"`
	Operations       []string           `json:"operations,omitempty"`
	Writes           []string           `json:"writes,omitempty"`
	Capability       []string           `json:"capabilityBoundaries,omitempty"`
	Error            string             `json:"error,omitempty"`
}

type reportCreateResult struct {
	SchemaVersion    int               `json:"schemaVersion"`
	OK               bool              `json:"ok"`
	ReportID         string            `json:"reportId,omitempty"`
	ReportName       string            `json:"reportName,omitempty"`
	TargetFolder     string            `json:"targetFolder,omitempty"`
	TemplateReportID string            `json:"templateReportId,omitempty"`
	DataSource       *reportDataSource `json:"dataSource,omitempty"`
	Parameters       map[string]string `json:"parameters,omitempty"`
	Verified         bool              `json:"verified"`
	Verification     string            `json:"verification"`
	PreviewStatus    string            `json:"previewStatus"`
	ArtifactDir      string            `json:"artifactDir,omitempty"`
	ErrorCode        string            `json:"errorCode,omitempty"`
	Phase            string            `json:"phase,omitempty"`
	Warnings         []string          `json:"warnings,omitempty"`
	Error            string            `json:"error,omitempty"`
}

type reportPreviewResult struct {
	SchemaVersion int    `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	ReportID      string `json:"reportId"`
	Format        string `json:"format"`
	Object        string `json:"object,omitempty"`
	OutPath       string `json:"outPath,omitempty"`
	Bytes         int    `json:"bytes,omitempty"`
	SHA256        string `json:"sha256,omitempty"`
	ContentType   string `json:"contentType,omitempty"`
	Status        string `json:"status"`
	ErrorCode     string `json:"errorCode,omitempty"`
	Error         string `json:"error,omitempty"`
}

func newReportsVACommands(cmd *cobra.Command, ioStreams cliIO, opts *reportsOptions) {
	cmd.AddCommand(newReportsPlanCommand(ioStreams, opts))
	cmd.AddCommand(newReportsCreateCommand(ioStreams, opts))
	cmd.AddCommand(newReportsPreviewCommand(ioStreams, opts))
}

func newReportsPlanCommand(ioStreams cliIO, opts *reportsOptions) *cobra.Command {
	var file string
	cmd := &cobra.Command{
		Use:   "plan",
		Short: "Parse and validate a dashboard spec without writing to Viya",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("file", file); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			spec, err := loadReportSpec(file)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			plan := planReport(spec)
			output, err := normalizeOutput(opts.cfg.Output)
			if err != nil {
				return err
			}
			if output == "json" {
				if err := writeJSON(ioStreams.stdout, plan); err != nil {
					return err
				}
			} else {
				fmt.Fprintf(ioStreams.stdout, "mode: %s\nname: %s\ntarget: %s\n", plan.Mode, plan.Name, plan.TargetFolder)
				for _, operation := range plan.Operations {
					fmt.Fprintf(ioStreams.stdout, "  - %s\n", operation)
				}
				if plan.Error != "" {
					fmt.Fprintf(ioStreams.stdout, "error: %s\n", plan.Error)
				}
			}
			if !plan.OK {
				return exitError{code: 2}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Dashboard spec in JSON or YAML")
	return cmd
}

func newReportsCreateCommand(ioStreams cliIO, opts *reportsOptions) *cobra.Command {
	var file string
	var artifactDir string
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a dashboard from an approved template or a limited from-scratch spec",
		Long: `Create a new Visual Analytics report.

Template mode copies an approved report with resultNameConflict=abort, so the
template and any existing report are never overwritten. Data source and
parameter operations are applied only after the copy succeeds, then the new
report is read back to verify the binding. The command does not claim a
dashboard is "verified usable" when the actual data source, parameters, or
preview cannot be confirmed.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("file", file); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			spec, err := loadReportSpec(file)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			plan := planReport(spec)
			if !plan.OK {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, fmt.Errorf("%s", plan.Error))
			}
			var artifact *artifactSession
			artifact, err = prepareArtifactDir(artifactDir)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			if artifact != nil {
				defer artifact.Close()
			}
			client, ctx, cancel, cfg, err := newConfiguredClientContext(cmd.Context(), opts.cfg)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, cfg.Output, err)
			}
			defer cancel()
			result := createReportFromSpec(ctx, client, spec, artifact)
			if artifact != nil {
				result.ArtifactDir = artifact.Dir
				if err := writeReportArtifacts(artifact.Dir, spec, plan, result); err != nil {
					result.ArtifactDir = ""
					result.Warnings = append(result.Warnings, "write report artifacts: "+err.Error())
				}
			}
			if cfg.Output == "json" {
				if err := writeJSON(ioStreams.stdout, result); err != nil {
					return err
				}
			} else {
				if result.Error != "" {
					fmt.Fprintf(ioStreams.stdout, "error: %s\n", result.Error)
				}
				fmt.Fprintf(ioStreams.stdout, "report: %s\n", result.ReportID)
				fmt.Fprintf(ioStreams.stdout, "name: %s\n", result.ReportName)
				fmt.Fprintf(ioStreams.stdout, "verification: %s\n", result.Verification)
				fmt.Fprintf(ioStreams.stdout, "preview: %s\n", result.PreviewStatus)
				if result.ArtifactDir != "" {
					fmt.Fprintf(ioStreams.stdout, "artifacts: %s\n", result.ArtifactDir)
				}
			}
			if !result.OK {
				return exitError{code: 1}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&file, "file", "", "Dashboard spec in JSON or YAML")
	cmd.Flags().StringVar(&artifactDir, "artifact-dir", "", "Optional new run directory for the plan, result, and manifest")
	return cmd
}

func newReportsPreviewCommand(ioStreams cliIO, opts *reportsOptions) *cobra.Command {
	var reportID string
	var format string
	var out string
	var object string
	var size string
	var force bool
	var filter string
	cmd := &cobra.Command{
		Use:   "preview",
		Short: "Render a dashboard or report object to PNG or PDF",
		Long: `Render a Visual Analytics report to PNG or PDF.

A requested object is passed as reportObject. If the deployment cannot render
that scope, the command fails; it never silently falls back to the whole report.
Filters are not supported by this command and are rejected rather than ignored.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			result := reportPreviewResult{SchemaVersion: cliResultSchemaVersion, ReportID: reportID, Format: format, Object: object, OutPath: out, ContentType: ""}
			fail := func(code string, err error) error {
				result.ErrorCode = code
				result.Error = err.Error()
				result.Status = "failed"
				return writeReportPreviewResult(ioStreams, opts.cfg.Output, result)
			}
			if err := requireFlag("id", reportID); err != nil {
				return fail("usage.missing_id", err)
			}
			if format != "png" && format != "pdf" {
				return fail("usage.invalid_format", fmt.Errorf("--format must be png or pdf"))
			}
			if strings.TrimSpace(out) == "" {
				return fail("usage.missing_output", fmt.Errorf("--out is required"))
			}
			if filter != "" {
				return fail("unsupported.filter", fmt.Errorf("report filters are not supported by this command; refusing to export the unfiltered report as if the filter were applied"))
			}
			if !force {
				if _, err := os.Stat(out); err == nil {
					return fail("output.exists", fmt.Errorf("%s already exists; pass --force to overwrite it", out))
				}
			}
			client, ctx, cancel, cfg, err := newConfiguredClientContext(cmd.Context(), opts.cfg)
			if err != nil {
				return fail("auth.failed", err)
			}
			defer cancel()
			var content []byte
			var contentType string
			if format == "png" {
				content, contentType, err = client.ExportVAReportPNG(ctx, reportID, viya.VAReportImageOptions{ReportObject: object, Size: size, WaitSeconds: 30})
			} else {
				content, err = client.ExportVAReportPDF(ctx, reportID, viya.VAReportPDFOptions{ReportObjects: object, WaitSeconds: 30})
				contentType = "application/pdf"
			}
			if err != nil {
				return fail("preview.failed", err)
			}
			if len(content) == 0 {
				return fail("preview.empty", fmt.Errorf("export returned no bytes"))
			}
			if err := os.MkdirAll(filepath.Dir(out), 0o700); err != nil && filepath.Dir(out) != "." {
				return fail("output.write_failed", err)
			}
			if err := os.WriteFile(out, content, 0o600); err != nil {
				return fail("output.write_failed", err)
			}
			result.OK = true
			result.Status = "rendered"
			result.Bytes = len(content)
			result.SHA256 = sha256HexBytes(content)
			result.ContentType = contentType
			return writeReportPreviewResult(ioStreams, cfg.Output, result)
		},
	}
	cmd.Flags().StringVar(&reportID, "id", "", "Report ID")
	cmd.Flags().StringVar(&format, "format", "png", "Export format: png or pdf")
	cmd.Flags().StringVar(&out, "out", "", "Output file path")
	cmd.Flags().StringVar(&object, "object", "", "Optional report object or page label to export")
	cmd.Flags().StringVar(&size, "size", "1200px,900px", "PNG image size, for example 1200px,900px")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite an existing output file")
	cmd.Flags().StringVar(&filter, "filter", "", "Unsupported: report filters are rejected")
	return cmd
}

func loadReportSpec(path string) (reportSpec, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return reportSpec{}, err
	}
	decoder := yaml.NewDecoder(bytes.NewReader(content))
	decoder.KnownFields(true)
	var spec reportSpec
	if err := decoder.Decode(&spec); err != nil {
		return reportSpec{}, fmt.Errorf("decode report spec %q: %w", path, err)
	}
	if spec.Version != reportSpecVersion {
		return reportSpec{}, fmt.Errorf("unsupported report spec version %d; only version %d is supported", spec.Version, reportSpecVersion)
	}
	if strings.TrimSpace(spec.Name) == "" {
		return reportSpec{}, fmt.Errorf("report spec name is required")
	}
	if spec.TargetFolder == "" {
		spec.TargetFolder = "/folders/folders/@myFolder"
	}
	return spec, nil
}

func planReport(spec reportSpec) reportPlanResult {
	result := reportPlanResult{
		SchemaVersion:    cliResultSchemaVersion,
		OK:               true,
		TemplateReportID: spec.TemplateReportID,
		TargetFolder:     spec.TargetFolder,
		Name:             spec.Name,
		DataSource:       spec.DataSource,
		Parameters:       spec.Parameters,
		Pages:            spec.Pages,
		Objects:          spec.Objects,
		Writes:           []string{},
	}
	var problems []string
	if spec.TemplateReportID != "" {
		result.Mode = "template-copy"
		result.Operations = append(result.Operations, "copy report "+spec.TemplateReportID, "resultNameConflict=abort")
		if spec.DataSource != nil {
			result.Operations = append(result.Operations, "updateData to "+spec.DataSource.Server+" / "+spec.DataSource.Library+"."+spec.DataSource.Table)
		}
		for _, name := range sortedKeys(spec.Parameters) {
			result.Operations = append(result.Operations, "setParameterValue "+name)
		}
		result.Writes = append(result.Writes, "create a new report copy in "+spec.TargetFolder)
	} else {
		result.Mode = "from-scratch"
		if spec.DataSource == nil {
			problems = append(problems, "from-scratch mode requires dataSource")
		}
		if len(spec.Objects) == 0 {
			problems = append(problems, "from-scratch mode requires at least one supported object")
		}
		result.Operations = append(result.Operations, "create report", "resultNameConflict=abort")
		if spec.DataSource != nil {
			result.Operations = append(result.Operations, "addData "+spec.DataSource.Server+" / "+spec.DataSource.Library+"."+spec.DataSource.Table)
		}
		for _, page := range spec.Pages {
			result.Operations = append(result.Operations, "addPage "+page.Name)
		}
		for _, object := range spec.Objects {
			if !supportedReportObject(object.Type) {
				problems = append(problems, fmt.Sprintf("object type %q is outside the verified capability boundary (supported: barChart, pieChart, listTable)", object.Type))
				continue
			}
			result.Operations = append(result.Operations, "addObject "+object.Type)
		}
		result.Writes = append(result.Writes, "create a new report in "+spec.TargetFolder)
	}
	if spec.DataSource != nil {
		if spec.DataSource.Server == "" || spec.DataSource.Library == "" || spec.DataSource.Table == "" {
			problems = append(problems, "dataSource requires server, library, and table")
		}
	}
	if len(problems) > 0 {
		result.OK = false
		result.Error = strings.Join(problems, "; ")
	}
	result.Capability = []string{
		"template copy with resultNameConflict=abort",
		"updateData and setParameterValue on the copied report",
		"from-scratch barChart, pieChart, and listTable objects only",
		"PDF/PNG preview without filters",
	}
	return result
}

func supportedReportObject(kind string) bool {
	switch kind {
	case "barChart", "pieChart", "listTable":
		return true
	default:
		return false
	}
}

func createReportFromSpec(ctx context.Context, client *viya.Client, spec reportSpec, artifact *artifactSession) reportCreateResult {
	result := reportCreateResult{
		SchemaVersion:    cliResultSchemaVersion,
		ReportName:       spec.Name,
		TargetFolder:     spec.TargetFolder,
		TemplateReportID: spec.TemplateReportID,
		DataSource:       spec.DataSource,
		Parameters:       spec.Parameters,
		PreviewStatus:    "not_requested",
		Verification:     "unverified",
	}
	operations := reportOpsFromSpec(spec)
	var created viya.VAReportOperationsResponse
	var err error
	if spec.TemplateReportID != "" {
		created, err = client.CopyVAReport(ctx, spec.TemplateReportID, viya.VAReportCopyRequest{
			ResultFolder:       spec.TargetFolder,
			ResultReportName:   spec.Name,
			ResultNameConflict: "abort",
		})
	} else {
		created, err = client.CreateVAReport(ctx, viya.VAReportOperationsRequest{
			Version:            1,
			ResultFolder:       spec.TargetFolder,
			ResultReportName:   spec.Name,
			ResultNameConflict: "abort",
			Operations:         operations,
		})
	}
	if err != nil {
		result.Error = readableReportError(err)
		result.ErrorCode = "report.create_failed"
		result.Phase = "create"
		return result
	}
	result.ReportID = created.ResultReportID
	if result.ReportID == "" {
		result.ReportID = created.ID
	}
	if result.ReportID == "" {
		result.Error = "report service did not return a result report ID; refusing to claim a dashboard was created"
		result.ErrorCode = "report.create_failed"
		result.Phase = "create"
		return result
	}
	if spec.TemplateReportID != "" && len(operations) > 0 {
		metadata, etag, metaErr := client.GetVAReportMetadata(ctx, result.ReportID)
		if metaErr != nil {
			result.Error = "report was copied but its metadata could not be read: " + metaErr.Error()
			result.ErrorCode = "report.verify_failed"
			result.Phase = "verify"
			return result
		}
		_ = metadata
		updated, updateErr := client.UpdateVAReport(ctx, result.ReportID, viya.VAReportOperationsRequest{
			Version:    1,
			Operations: operations,
		}, etag)
		if updateErr != nil {
			result.Error = "report was copied but data/parameter binding failed: " + readableReportError(updateErr)
			result.ErrorCode = "report.binding_failed"
			result.Phase = "bind"
			return result
		}
		if updated.ResultReportID != "" && updated.ResultReportID != result.ReportID {
			result.Warnings = append(result.Warnings, "binding update returned a different report ID: "+updated.ResultReportID)
		}
	}

	verified, verificationErr := verifyReportBinding(ctx, client, result.ReportID, spec)
	if verificationErr != nil {
		result.Error = verificationErr.Error()
		result.ErrorCode = "report.verification_failed"
		result.Phase = "verify"
		return result
	}
	result.Verified = true
	result.Verification = verified
	result.OK = true
	return result
}

func reportOpsFromSpec(spec reportSpec) []map[string]any {
	var operations []map[string]any
	if spec.DataSource != nil {
		cas := map[string]any{"server": spec.DataSource.Server, "library": spec.DataSource.Library, "table": spec.DataSource.Table}
		if spec.TemplateReportID != "" {
			operations = append(operations, map[string]any{"updateData": map[string]any{"data": map[string]any{"cas": cas}}})
		} else {
			operations = append(operations, map[string]any{"addData": map[string]any{"cas": cas}})
		}
	}
	if spec.TemplateReportID == "" {
		for _, page := range spec.Pages {
			operations = append(operations, map[string]any{"addPage": map[string]any{"pageName": page.Name, "pagePosition": page.Position}})
		}
		for _, object := range spec.Objects {
			objectBody := map[string]any{
				"dataSource": defaultStringValue(object.DataSource, tableName(spec.DataSource)),
			}
			if len(object.DataRoles) > 0 {
				objectBody["dataRoles"] = object.DataRoles
			}
			op := map[string]any{
				"addObject": map[string]any{
					"object": map[string]any{object.Type: objectBody},
					"placement": map[string]any{
						"page": map[string]any{"target": defaultStringValue(object.Page, "Page 1"), "position": "start"},
					},
				},
			}
			operations = append(operations, op)
		}
	}
	for _, name := range sortedKeys(spec.Parameters) {
		operations = append(operations, map[string]any{"setParameterValue": map[string]any{"name": name, "value": spec.Parameters[name]}})
	}
	return operations
}

func verifyReportBinding(ctx context.Context, client *viya.Client, reportID string, spec reportSpec) (string, error) {
	content, err := client.GetVAReportContent(ctx, reportID)
	if err != nil {
		return "", fmt.Errorf("read back new report %s: %w", reportID, err)
	}
	encoded, err := json.Marshal(content)
	if err != nil {
		return "", err
	}
	if len(encoded) == 0 || string(encoded) == "null" || string(encoded) == "{}" {
		return "", fmt.Errorf("new report %s returned empty content; binding cannot be verified", reportID)
	}
	text := string(encoded)
	if spec.DataSource == nil && len(spec.Parameters) == 0 {
		return "read back new report content; no data source or parameter change was requested", nil
	}
	if spec.DataSource != nil && !strings.Contains(text, spec.DataSource.Table) {
		return "", fmt.Errorf("new report %s does not reference the requested data source table %q; it may still point at the template data source", reportID, spec.DataSource.Table)
	}
	for name := range spec.Parameters {
		if !strings.Contains(text, name) {
			return "", fmt.Errorf("new report %s does not expose requested parameter %q in its content; parameter effectiveness could not be verified", reportID, name)
		}
	}
	return "read back new report content and found the requested data source and parameter names", nil
}

func readableReportError(err error) string {
	var apiErr *viya.APIError
	if errors.As(err, &apiErr) {
		switch apiErr.StatusCode {
		case 409:
			return "a report with the target name already exists in the destination folder; choose a new name (this command never overwrites)"
		case 403:
			return "permission denied while creating or binding the report"
		}
	}
	return err.Error()
}

func tableName(ds *reportDataSource) string {
	if ds == nil {
		return ""
	}
	return ds.Table
}

func defaultStringValue(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func writeReportPreviewResult(ioStreams cliIO, output string, result reportPreviewResult) error {
	output, err := normalizeOutput(output)
	if err != nil {
		return err
	}
	if output == "json" {
		if err := writeJSON(ioStreams.stdout, result); err != nil {
			return err
		}
	} else if result.OK {
		fmt.Fprintf(ioStreams.stdout, "rendered report %s %s to %s (%d bytes)\n", result.ReportID, result.Format, result.OutPath, result.Bytes)
	} else {
		fmt.Fprintf(ioStreams.stdout, "error: %s\n", result.Error)
	}
	if result.OK {
		return nil
	}
	return exitError{code: 1}
}

func writeReportArtifacts(dir string, spec reportSpec, plan reportPlanResult, result reportCreateResult) error {
	if dir == "" {
		return nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	specJSON, err := json.MarshalIndent(spec, "", "  ")
	if err != nil {
		return err
	}
	planJSON, err := json.MarshalIndent(plan, "", "  ")
	if err != nil {
		return err
	}
	resultJSON, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "spec.json"), specJSON, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "plan.json"), planJSON, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "result.json"), resultJSON, 0o600); err != nil {
		return err
	}
	manifest := map[string]any{
		"schemaVersion": cliResultSchemaVersion,
		"kind":          "visual-analytics-report",
		"runId":         newRunID(),
		"reportId":      result.ReportID,
		"reportName":    result.ReportName,
		"templateId":    result.TemplateReportID,
		"verified":      result.Verified,
		"verification":  result.Verification,
		"previewStatus": result.PreviewStatus,
		"specSha256":    sha256HexBytes(specJSON),
		"resultSha256":  sha256HexBytes(resultJSON),
	}
	manifestJSON, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "manifest.json"), manifestJSON, 0o600)
}
