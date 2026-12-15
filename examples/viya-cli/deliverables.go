package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/dingdayu/go-viya"
)

const (
	deliverableCollected    = "collected"
	deliverableMissing      = "missing"
	deliverableUnreadable   = "unreadable"
	deliverableIncomplete   = "incomplete"
	deliverableUnsupported  = "unsupported"
	deliverableNotRequested = "not_requested"
)

// deliverableFile records one expected SAS output file. File collection is
// distinct from SAS execution: a completed job with a missing TLF is not a
// deliverable success.
type deliverableFile struct {
	Name      string `json:"name"`
	Status    string `json:"status"`
	Required  bool   `json:"required"`
	Path      string `json:"path,omitempty"`
	Size      int    `json:"size,omitempty"`
	SHA256    string `json:"sha256,omitempty"`
	SourceJob string `json:"sourceJob,omitempty"`
	Source    string `json:"source,omitempty"`
	Error     string `json:"error,omitempty"`
}

type deliverableBundle struct {
	Status    string            `json:"status"`
	Expected  int               `json:"expected"`
	Collected int               `json:"collected"`
	Missing   int               `json:"missing"`
	Files     []deliverableFile `json:"files,omitempty"`
	Reason    string            `json:"reason,omitempty"`
}

func newDeliverableBundle() deliverableBundle {
	return deliverableBundle{Status: deliverableNotRequested}
}

// collectBatchDeliverables downloads declared files from a Batch file set into
// the run directory and verifies their bytes. It never treats a missing file as
// an empty successful output.
func collectBatchDeliverables(ctx context.Context, client *viya.Client, fileSetID, jobID, artifactDir string, expected []string) deliverableBundle {
	bundle := deliverableBundle{Status: deliverableCollected, Expected: len(expected)}
	if len(expected) == 0 {
		return newDeliverableBundle()
	}
	if artifactDir == "" {
		bundle.Status = deliverableUnsupported
		bundle.Reason = "expected files were declared but no --artifact-dir was provided; refusing to report collection without a destination"
		for _, name := range expected {
			bundle.Files = append(bundle.Files, deliverableFile{Name: name, Required: true, Status: deliverableUnsupported, SourceJob: jobID})
		}
		bundle.Missing = len(expected)
		return bundle
	}

	for _, name := range expected {
		entry := deliverableFile{Name: name, Required: true, SourceJob: jobID, Source: "batch-file-set"}
		if err := validateDeliverableName(name); err != nil {
			entry.Status = deliverableUnreadable
			entry.Error = err.Error()
			bundle.Files = append(bundle.Files, entry)
			bundle.Missing++
			bundle.Status = deliverableIncomplete
			continue
		}
		content, err := client.DownloadBatchFile(ctx, fileSetID, name)
		if err != nil {
			if viya.IsNotFound(err) {
				entry.Status = deliverableMissing
				entry.Error = "file is not present in the Batch file set"
			} else {
				entry.Status = deliverableUnreadable
				entry.Error = err.Error()
			}
			bundle.Files = append(bundle.Files, entry)
			bundle.Missing++
			bundle.Status = deliverableIncomplete
			continue
		}
		target, err := resolveWithinRoot(artifactDir, filepath.Join("files", name))
		if err != nil {
			entry.Status = deliverableUnreadable
			entry.Error = err.Error()
			bundle.Files = append(bundle.Files, entry)
			bundle.Missing++
			bundle.Status = deliverableIncomplete
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			entry.Status = deliverableUnreadable
			entry.Error = err.Error()
			bundle.Files = append(bundle.Files, entry)
			bundle.Missing++
			bundle.Status = deliverableIncomplete
			continue
		}
		if err := writeFileExclusive(target, content, 0o600); err != nil {
			entry.Status = deliverableUnreadable
			entry.Error = err.Error()
			bundle.Files = append(bundle.Files, entry)
			bundle.Missing++
			bundle.Status = deliverableIncomplete
			continue
		}
		relative, _ := filepath.Rel(artifactDir, target)
		entry.Status = deliverableCollected
		entry.Path = filepath.ToSlash(relative)
		entry.Size = len(content)
		entry.SHA256 = sha256HexBytes(content)
		bundle.Files = append(bundle.Files, entry)
		bundle.Collected++
	}

	if bundle.Collected != bundle.Expected {
		bundle.Status = deliverableIncomplete
	}
	return bundle
}

func validateDeliverableName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("expected file name is empty")
	}
	if filepath.IsAbs(name) {
		return fmt.Errorf("expected file %q must be a relative name inside the Batch file set", name)
	}
	cleaned := filepath.Clean(name)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(filepath.Separator)) {
		return fmt.Errorf("expected file %q must be a relative name inside the Batch file set", name)
	}
	return nil
}

// validateExpectedFiles rejects a collection request that has no destination or
// contains duplicate/invalid names before any remote job is submitted.
func validateExpectedFiles(names []string, artifactDir string) error {
	if len(names) == 0 {
		return nil
	}
	if strings.TrimSpace(artifactDir) == "" {
		return usageErrorf("--expect-file requires --artifact-dir so collected files have a new, verified destination")
	}
	seen := map[string]struct{}{}
	for _, name := range names {
		if err := validateDeliverableName(name); err != nil {
			return usageError{err: err}
		}
		cleaned := filepath.ToSlash(filepath.Clean(name))
		if _, ok := seen[cleaned]; ok {
			return usageErrorf("expected file %q is declared more than once", name)
		}
		seen[cleaned] = struct{}{}
	}
	return nil
}

func (b deliverableBundle) complete() bool {
	return b.Status == deliverableCollected && b.Expected > 0 && b.Collected == b.Expected
}
