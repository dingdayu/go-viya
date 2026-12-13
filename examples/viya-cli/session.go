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

type sessionOptions struct {
	cfg cliConfig
}

type sessionCleanupResult struct {
	OK      bool                `json:"ok"`
	DryRun  bool                `json:"dryRun,omitempty"`
	Matched []sessionCleanupRow `json:"matched,omitempty"`
	Deleted []string            `json:"deleted,omitempty"`
	Failed  []sessionCleanupRow `json:"failed,omitempty"`
	Error   string              `json:"error,omitempty"`
}

type sessionCleanupRow struct {
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	State   string `json:"state,omitempty"`
	Created string `json:"created,omitempty"`
	Error   string `json:"error,omitempty"`
}

func newSessionCommand(ioStreams cliIO) *cobra.Command {
	opts := &sessionOptions{cfg: cliConfig{Timeout: 5 * time.Minute}}
	cmd := &cobra.Command{
		Use:   "session",
		Short: "List, inspect, and reclaim Compute sessions",
		Long: `List, inspect, and delete Compute sessions.

run and workflow delete the sessions they create unless --keep-session is set.
Use this command group to find and reclaim sessions that were intentionally
kept, or sessions left behind by interrupted runs.`,
	}
	addConfigFlags(cmd.PersistentFlags(), &opts.cfg)
	cmd.AddCommand(newSessionListCommand(ioStreams, opts))
	cmd.AddCommand(newSessionGetCommand(ioStreams, opts))
	cmd.AddCommand(newSessionDeleteCommand(ioStreams, opts))
	cmd.AddCommand(newSessionCleanupCommand(ioStreams, opts))
	return cmd
}

func newSessionListCommand(ioStreams cliIO, opts *sessionOptions) *cobra.Command {
	var limit int
	var filterName string
	cmd := &cobra.Command{
		Use:   "list",
		Short: "List Compute sessions",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				sessions, err := listComputeSessions(ctx, client, limit, filterName)
				if err != nil {
					return nil, err
				}
				return sessions, nil
			})
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 50, "Maximum sessions to return")
	cmd.Flags().StringVar(&filterName, "filter-name", "", "Case-insensitive session name substring filter")
	return cmd
}

func newSessionGetCommand(ioStreams cliIO, opts *sessionOptions) *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "get",
		Short: "Get Compute session metadata and state",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("id", id); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				return client.GetComputeSessionInfo(ctx, id)
			})
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "Compute session ID")
	return cmd
}

func newSessionDeleteCommand(ioStreams cliIO, opts *sessionOptions) *cobra.Command {
	var id string
	cmd := &cobra.Command{
		Use:   "delete",
		Short: "Delete a Compute session",
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := requireFlag("id", id); err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			return runViyaCommand(ioStreams, opts.cfg, func(ctx context.Context, client *viya.Client) (any, error) {
				if err := client.DeleteComputeSession(ctx, id); err != nil {
					return nil, err
				}
				return fmt.Sprintf("Session %s deleted.", id), nil
			})
		},
	}
	cmd.Flags().StringVar(&id, "id", "", "Compute session ID")
	return cmd
}

func newSessionCleanupCommand(ioStreams cliIO, opts *sessionOptions) *cobra.Command {
	var filterName string
	var olderThan time.Duration
	var limit int
	var dryRun bool
	cmd := &cobra.Command{
		Use:   "cleanup",
		Short: "Delete Compute sessions selected by name and age",
		Long: `Delete Compute sessions that match a name substring and/or are older than
a duration. At least one selector is required so an accidental cleanup cannot
delete every session visible to the caller.`,
		Example: `  viya-cli session cleanup --filter-name viya-cli- --dry-run
  viya-cli session cleanup --filter-name viya-cli- --older-than 2h
  viya-cli session cleanup --older-than 24h --limit 20 -o json`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(filterName) == "" && olderThan <= 0 {
				err := fmt.Errorf("pass --filter-name, --older-than, or both so cleanup is scoped")
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			if limit < 1 {
				err := fmt.Errorf("--limit must be at least 1")
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			client, ctx, cancel, cfg, err := newConfiguredClient(opts.cfg)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, opts.cfg.Output, err)
			}
			defer cancel()
			result, err := cleanupComputeSessions(ctx, client, filterName, olderThan, limit, dryRun)
			if err != nil {
				return writeCommandFailure(ioStreams.stdout, cfg.Output, err)
			}
			if err := writeSessionCleanupOutput(ioStreams.stdout, cfg.Output, result); err != nil {
				return err
			}
			if !result.OK {
				return exitError{code: 1}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&filterName, "filter-name", "", "Case-insensitive session name substring filter")
	cmd.Flags().DurationVar(&olderThan, "older-than", 0, "Only sessions created at least this long ago")
	cmd.Flags().IntVar(&limit, "limit", 100, "Maximum sessions to delete")
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "Report matching sessions without deleting them")
	return cmd
}

func listComputeSessions(ctx context.Context, client *viya.Client, limit int, filterName string) (viya.ComputeSessionsResponse, error) {
	filterName = strings.ToLower(strings.TrimSpace(filterName))
	if filterName == "" {
		return client.GetComputeSessionsList(ctx, viya.ListOptions{Limit: limit})
	}

	var sessions viya.ComputeSessionsResponse
	for session, err := range viya.ListAll[viya.ComputeSession](ctx, client, "/compute/sessions", viya.ListOptions{Limit: 100}) {
		if err != nil {
			return sessions, err
		}
		if !strings.Contains(strings.ToLower(session.Name), filterName) {
			continue
		}
		sessions.Items = append(sessions.Items, session)
		sessions.Count++
		if limit > 0 && len(sessions.Items) >= limit {
			break
		}
	}
	return sessions, nil
}

func cleanupComputeSessions(ctx context.Context, client *viya.Client, filterName string, olderThan time.Duration, limit int, dryRun bool) (sessionCleanupResult, error) {
	result := sessionCleanupResult{OK: true, DryRun: dryRun}
	filterName = strings.ToLower(strings.TrimSpace(filterName))
	cutoff := time.Time{}
	if olderThan > 0 {
		cutoff = time.Now().Add(-olderThan)
	}

	var matched []viya.ComputeSession
	for session, err := range viya.ListAll[viya.ComputeSession](ctx, client, "/compute/sessions", viya.ListOptions{Limit: 100}) {
		if err != nil {
			return result, err
		}
		if filterName != "" && !strings.Contains(strings.ToLower(session.Name), filterName) {
			continue
		}
		if !cutoff.IsZero() && (session.CreationTimeStamp.IsZero() || session.CreationTimeStamp.After(cutoff)) {
			continue
		}
		matched = append(matched, session)
		if len(matched) >= limit {
			break
		}
	}

	for _, session := range matched {
		row := sessionCleanupRow{
			ID:      session.ID,
			Name:    session.Name,
			State:   session.State,
			Created: formatSessionTime(session.CreationTimeStamp),
		}
		result.Matched = append(result.Matched, row)
		if dryRun {
			continue
		}
		if err := client.DeleteComputeSession(ctx, session.ID); err != nil {
			row.Error = err.Error()
			result.Failed = append(result.Failed, row)
			continue
		}
		result.Deleted = append(result.Deleted, session.ID)
	}
	if len(result.Failed) > 0 {
		result.OK = false
		result.Error = fmt.Sprintf("%d session delete(s) failed", len(result.Failed))
	}
	return result, nil
}

func formatSessionTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.Format(time.RFC3339)
}

func writeSessionCleanupOutput(w io.Writer, format string, result sessionCleanupResult) error {
	format, err := normalizeOutput(format)
	if err != nil {
		return err
	}
	if format == "json" {
		return writeJSON(w, result)
	}
	return writeSessionCleanupText(w, result)
}
