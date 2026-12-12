package main

import "strings"

type sasDiagnostic struct {
	Severity string `json:"severity"`
	Line     int    `json:"line"`
	Message  string `json:"message"`
}

func parseSASDiagnostics(log string, includeNotes bool) []sasDiagnostic {
	lines := strings.Split(log, "\n")
	diagnostics := make([]sasDiagnostic, 0)
	for i, line := range lines {
		text := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(text, "ERROR"):
			diagnostics = append(diagnostics, sasDiagnostic{Severity: "error", Line: i + 1, Message: text})
		case strings.HasPrefix(text, "WARNING"):
			diagnostics = append(diagnostics, sasDiagnostic{Severity: "warning", Line: i + 1, Message: text})
		case includeNotes && strings.HasPrefix(text, "NOTE"):
			diagnostics = append(diagnostics, sasDiagnostic{Severity: "note", Line: i + 1, Message: text})
		}
	}
	return diagnostics
}
