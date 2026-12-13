package main

import (
	"context"
	"strings"

	"github.com/dingdayu/go-viya"
)

const computeEvidencePageSize = 1000

// collectComputeEvidence reads Compute log and listing output through the
// documented typed collection first and falls back to the text endpoint for
// deployments whose media negotiation differs.
//
// The returned parts distinguish:
//   - complete: the typed collection was read through its last page, or a text
//     response was accepted as a compatibility fallback;
//   - empty: the endpoint answered successfully with no content;
//   - partial: paging stopped early or count/items disagreed;
//   - missing: the endpoint returned 404 or failed before any content.
func collectComputeEvidence(ctx context.Context, client *viya.Client, sessionID, jobID string, wantLog, wantListing bool) (bundle evidenceBundle, logText, listingText string, warnings []string) {
	bundle = evidenceBundle{Log: newEvidencePart(evidenceNotRequested), Listing: newEvidencePart(evidenceNotRequested)}

	if wantLog {
		var err error
		logText, bundle.Log, err = collectComputeOutput(ctx, client, sessionID, jobID, "log")
		if err != nil {
			warnings = append(warnings, "get log: "+err.Error())
		} else if bundle.Log.Status == evidencePartial {
			warnings = append(warnings, "SAS log evidence is partial; diagnostics may be incomplete")
		}
	}
	if wantListing {
		var err error
		listingText, bundle.Listing, err = collectComputeOutput(ctx, client, sessionID, jobID, "listing")
		if err != nil {
			warnings = append(warnings, "get listing: "+err.Error())
		}
	}
	return bundle, logText, listingText, warnings
}

func collectComputeOutput(ctx context.Context, client *viya.Client, sessionID, jobID, kind string) (string, evidencePart, error) {
	lines := make([]string, 0)
	start := 0
	count := -1
	for {
		page, err := getComputeOutputPage(ctx, client, sessionID, jobID, kind, start)
		if err != nil {
			if start == 0 {
				return collectComputeOutputTextFallback(ctx, client, sessionID, jobID, kind, err)
			}
			text := strings.Join(lines, "\n")
			part := evidenceTextPart(text, evidencePartial, "typed")
			part.Error = err.Error()
			return text, part, nil
		}
		for _, item := range page.Items {
			lines = append(lines, item.Line)
		}
		if page.Count > 0 {
			count = page.Count
		}
		if len(page.Items) == 0 {
			break
		}
		collected := len(lines)
		if count > 0 && collected >= count {
			break
		}
		pageSize := page.Limit
		if pageSize <= 0 {
			pageSize = len(page.Items)
		}
		if len(page.Items) < pageSize {
			// A short page ends the collection. If count still reports more,
			// the next status check marks the evidence partial.
			break
		}
		start += len(page.Items)
		if start > 1_000_000 {
			text := strings.Join(lines, "\n")
			part := evidenceTextPart(text, evidencePartial, "typed")
			part.Error = "log exceeds the local collection limit"
			return text, part, nil
		}
	}

	text := strings.Join(lines, "\n")
	status := evidenceComplete
	if count > 0 && len(lines) < count {
		status = evidencePartial
	}
	if len(lines) == 0 && count <= 0 {
		// Some deployments return a text body with HTTP 200 for the typed
		// Accept. An empty typed page is not proof of an empty log; try the
		// documented text representation once before declaring it empty.
		fallbackText, fallbackPart, fallbackErr := collectComputeOutputTextFallback(ctx, client, sessionID, jobID, kind, nil)
		if fallbackErr == nil && strings.TrimSpace(fallbackText) != "" {
			return fallbackText, fallbackPart, nil
		}
		status = evidenceEmpty
	}
	return text, evidenceTextPart(text, status, "typed"), nil
}

func getComputeOutputPage(ctx context.Context, client *viya.Client, sessionID, jobID, kind string, start int) (viya.ComputeLogLinesResponse, error) {
	opts := viya.ListOptions{Start: start, Limit: computeEvidencePageSize}
	if kind == "listing" {
		return client.GetComputeJobListingPage(ctx, sessionID, jobID, opts)
	}
	return client.GetComputeJobLogPage(ctx, sessionID, jobID, opts)
}

func collectComputeOutputTextFallback(ctx context.Context, client *viya.Client, sessionID, jobID, kind string, typedErr error) (string, evidencePart, error) {
	// A missing resource is missing in both representations. Do not turn a 404
	// into an empty but "complete" log.
	if viya.IsNotFound(typedErr) {
		part := newEvidencePart(evidenceMissing)
		part.Error = typedErr.Error()
		return "", part, nil
	}
	if viya.IsUnauthorized(typedErr) || viya.IsForbidden(typedErr) {
		part := newEvidencePart(evidenceMissing)
		part.Error = typedErr.Error()
		return "", part, typedErr
	}

	var text string
	var err error
	if kind == "listing" {
		text, err = client.GetComputeJobListingText(ctx, sessionID, jobID)
	} else {
		text, err = client.GetComputeJobLogText(ctx, sessionID, jobID)
	}
	if err != nil {
		if viya.IsNotFound(err) {
			part := newEvidencePart(evidenceMissing)
			part.Error = err.Error()
			return "", part, nil
		}
		part := newEvidencePart(evidenceMissing)
		part.Error = err.Error()
		return "", part, err
	}
	status := evidenceComplete
	if strings.TrimSpace(text) == "" {
		status = evidenceEmpty
	}
	part := evidenceTextPart(text, status, "text-fallback")
	return text, part, nil
}

func evidenceTextPart(text string, status string, source string) evidencePart {
	part := evidencePart{
		Status: status,
		Source: source,
		Bytes:  len(text),
		SHA256: sha256Hex(text),
	}
	if text != "" {
		part.Lines = strings.Count(text, "\n") + 1
	}
	return part
}
