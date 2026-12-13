package main

import (
	"fmt"
	"strings"
)

// cliResultSchemaVersion versions the machine-readable result envelope. Bump it
// when a field is removed or its meaning changes; adding fields is compatible.
const cliResultSchemaVersion = 1

// Execution and QC states are intentionally separate. A finished SAS job is not
// automatically a QC pass, and a QC pass does not approve a statistical result.
const (
	statusAccepted  = "accepted"
	statusSucceeded = "succeeded"
	statusWarning   = "warning"
	statusFailed    = "failed"
	statusCanceled  = "canceled"
	statusTimedOut  = "timedOut"
	statusUnknown   = "unknown"

	qcPassed     = "passed"
	qcFailed     = "failed"
	qcIncomplete = "incomplete"
	qcNotRun     = "not_run"

	evidenceComplete     = "complete"
	evidencePartial      = "partial"
	evidenceEmpty        = "empty"
	evidenceMissing      = "missing"
	evidenceNotRequested = "not_requested"
)

// QC policies. "errors" is the default: a SAS ERROR fails the run even when the
// Compute job itself reports state completed. "warnings" (also selected by the
// legacy --fail-on-warning flag) adds warnings. "strict" additionally requires
// complete log evidence. "off" records diagnostics without gating.
const (
	qcPolicyOff      = "off"
	qcPolicyErrors   = "errors"
	qcPolicyWarnings = "warnings"
	qcPolicyStrict   = "strict"
)

type qcSummary struct {
	Policy   string   `json:"policy"`
	Status   string   `json:"status"`
	Errors   int      `json:"errors"`
	Warnings int      `json:"warnings"`
	Messages []string `json:"messages,omitempty"`
}

type evidencePart struct {
	Status string `json:"status"`
	Source string `json:"source,omitempty"`
	Lines  int    `json:"lines,omitempty"`
	Bytes  int    `json:"bytes,omitempty"`
	SHA256 string `json:"sha256,omitempty"`
	Error  string `json:"error,omitempty"`
}

type evidenceBundle struct {
	Log     evidencePart `json:"log"`
	Listing evidencePart `json:"listing"`
}

type resumeInfo struct {
	ContextID    string `json:"contextId,omitempty"`
	ContextName  string `json:"contextName,omitempty"`
	JobRequestID string `json:"jobRequestId,omitempty"`
	SessionID    string `json:"sessionId,omitempty"`
	JobID        string `json:"jobId,omitempty"`
	FileSetID    string `json:"fileSetId,omitempty"`
}

func newEvidencePart(status string) evidencePart {
	return evidencePart{Status: status}
}

func normalizeQCPolicy(value string, failOnWarning bool) (string, error) {
	if value == "" {
		if failOnWarning {
			return qcPolicyWarnings, nil
		}
		return qcPolicyErrors, nil
	}
	switch strings.ToLower(strings.TrimSpace(value)) {
	case qcPolicyOff:
		return qcPolicyOff, nil
	case qcPolicyErrors:
		return qcPolicyErrors, nil
	case qcPolicyWarnings:
		return qcPolicyWarnings, nil
	case qcPolicyStrict:
		return qcPolicyStrict, nil
	default:
		return "", fmt.Errorf("unsupported --qc policy %q; use off, errors, warnings, or strict", value)
	}
}

// classifyComputeStatus maps the Compute job state and log diagnostics to an
// execution status. It never treats "completed" alone as success: a completed
// job with a SAS ERROR is failed, and a completed job whose log could not be
// read is unknown rather than silently successful.
func classifyComputeStatus(state string, diagnostics []sasDiagnostic, logEvidence evidencePart) string {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "completed":
		hasError, hasWarning := diagnosticCounts(diagnostics)
		switch {
		case hasError > 0:
			return statusFailed
		case logEvidence.Status == evidenceMissing || logEvidence.Status == evidencePartial:
			return statusUnknown
		case hasWarning > 0:
			return statusWarning
		default:
			return statusSucceeded
		}
	case "failed", "error":
		return statusFailed
	case "canceled", "cancelled":
		return statusCanceled
	case "timedout", "timed_out":
		return statusTimedOut
	case "pending", "running", "submitted", "accepted":
		return statusAccepted
	default:
		return statusUnknown
	}
}

func diagnosticCounts(diagnostics []sasDiagnostic) (errors int, warnings int) {
	for _, diagnostic := range diagnostics {
		switch diagnostic.Severity {
		case "error":
			errors++
		case "warning":
			warnings++
		}
	}
	return errors, warnings
}

// evaluateQC applies one policy consistently across run, workflow, jobs, and
// batch. Missing or partial log evidence is incomplete; strict QC fails it.
func evaluateQC(policy string, diagnostics []sasDiagnostic, logEvidence evidencePart, extraMessages ...string) qcSummary {
	summary := qcSummary{Policy: policy, Status: qcNotRun}
	errors, warnings := diagnosticCounts(diagnostics)
	summary.Errors = errors
	summary.Warnings = warnings
	summary.Messages = append(summary.Messages, extraMessages...)

	switch policy {
	case qcPolicyOff:
		return summary
	case qcPolicyErrors, qcPolicyWarnings, qcPolicyStrict:
	default:
		policy = qcPolicyErrors
		summary.Policy = policy
	}

	summary.Status = qcPassed
	if errors > 0 {
		summary.Status = qcFailed
		summary.Messages = append(summary.Messages, fmt.Sprintf("SAS log contains %d ERROR diagnostic(s)", errors))
	}
	if (policy == qcPolicyWarnings || policy == qcPolicyStrict) && warnings > 0 {
		summary.Status = qcFailed
		summary.Messages = append(summary.Messages, fmt.Sprintf("SAS log contains %d WARNING diagnostic(s); warnings are not permitted by the selected QC policy", warnings))
	}
	if logEvidence.Status == evidenceMissing || logEvidence.Status == evidencePartial {
		summary.Status = qcFailed
		summary.Messages = append(summary.Messages, "SAS log evidence is "+logEvidence.Status+"; QC cannot pass on incomplete evidence")
	} else if policy == qcPolicyStrict && logEvidence.Status != evidenceComplete {
		summary.Status = qcFailed
		summary.Messages = append(summary.Messages, "strict QC requires a complete SAS log; evidence is "+logEvidence.Status)
	}
	return summary
}

func statusOK(executionStatus string, qc qcSummary) bool {
	if qc.Status == qcFailed {
		return false
	}
	switch executionStatus {
	case statusSucceeded, statusWarning, statusAccepted:
		return true
	default:
		return false
	}
}

func exitCodeFor(outcome string) int {
	switch outcome {
	case "usage":
		return 2
	case "auth":
		return 3
	case "qc":
		return 4
	case "artifact", "evidence":
		return 5
	default:
		return 1
	}
}
