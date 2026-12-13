package main

import (
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"
)

//go:embed skills/clinical-stats
var clinicalStatsFiles embed.FS

//go:embed skills/clinical-stats/SKILL.md
var clinicalStatsSkill []byte

type embeddedSkill struct {
	Name        string
	Description string
	Root        string
	Files       embed.FS
	Content     []byte
}

var embeddedSkills = []embeddedSkill{
	{
		Name:        "clinical-stats",
		Description: "Run and audit SAS clinical statistical programs with auditable artifacts and Viya evidence.",
		Root:        "skills/clinical-stats",
		Files:       clinicalStatsFiles,
		Content:     clinicalStatsSkill,
	},
}

func newSkillsCommand(ioStreams cliIO) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "skills",
		Short: "Inspect and install bundled agent skills",
	}
	cmd.AddCommand(newSkillsListCommand(ioStreams))
	cmd.AddCommand(newSkillsInstallCommand(ioStreams))
	return cmd
}

func newSkillsListCommand(ioStreams cliIO) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List bundled skills and their files",
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, skill := range embeddedSkills {
				if _, err := fmt.Fprintf(ioStreams.stdout, "%s\t%s\n", skill.Name, skill.Description); err != nil {
					return err
				}
				files, err := skill.relativeFiles()
				if err != nil {
					return err
				}
				for _, file := range files {
					if _, err := fmt.Fprintf(ioStreams.stdout, "  %s\n", file); err != nil {
						return err
					}
				}
			}
			return nil
		},
	}
}

func newSkillsInstallCommand(ioStreams cliIO) *cobra.Command {
	var dir string
	var project bool
	var user bool
	var force bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install bundled skills into a project or user skills directory",
		Long: `Install the embedded clinical-stats skill and its references.

A binary release embeds everything it needs; do not return to a source checkout
to run go install. The default destination is ./skills. Use --project for
./.opencode/skills or --user for ~/.config/opencode/skills so OpenCode discovers
the skill automatically. Existing files are never overwritten without --force;
an identical reinstall is reported as already installed.`,
		Example: `  viya-cli skills install --project
  viya-cli skills install --user
  viya-cli skills install --dir ./skills
  viya-cli skills install --project --force`,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, err := resolveSkillsTarget(dir, project, user)
			if err != nil {
				return err
			}
			for _, skill := range embeddedSkills {
				if err := installEmbeddedSkill(ioStreams, skill, target, force); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "skills", "Destination skills directory")
	cmd.Flags().BoolVar(&project, "project", false, "Install to ./.opencode/skills for this project")
	cmd.Flags().BoolVar(&user, "user", false, "Install to ~/.config/opencode/skills for the current user")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite files that differ from the embedded skill")
	return cmd
}

func resolveSkillsTarget(dir string, project, user bool) (string, error) {
	count := 0
	if project {
		count++
	}
	if user {
		count++
	}
	if count > 1 {
		return "", fmt.Errorf("--project and --user are mutually exclusive")
	}
	if project {
		return ".opencode/skills", nil
	}
	if user {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("resolve home directory: %w", err)
		}
		return filepath.Join(home, ".config", "opencode", "skills"), nil
	}
	if strings.TrimSpace(dir) == "" {
		return "", fmt.Errorf("--dir must not be empty")
	}
	return dir, nil
}

func installEmbeddedSkill(ioStreams cliIO, skill embeddedSkill, targetRoot string, force bool) error {
	files, err := skill.relativeFiles()
	if err != nil {
		return err
	}
	targetDir := filepath.Join(targetRoot, skill.Name)
	conflicts := []string{}
	for _, relative := range files {
		content, err := fs.ReadFile(skill.Files, filepath.ToSlash(filepath.Join(skill.Root, relative)))
		if err != nil {
			return fmt.Errorf("read embedded skill file %s: %w", relative, err)
		}
		target := filepath.Join(targetDir, relative)
		existing, readErr := os.ReadFile(target)
		if readErr == nil {
			if string(existing) == string(content) {
				continue
			}
			conflicts = append(conflicts, target)
			continue
		}
		if !os.IsNotExist(readErr) {
			return fmt.Errorf("inspect %s: %w", target, readErr)
		}
	}
	if len(conflicts) > 0 && !force {
		return fmt.Errorf("skill %s has %d modified file(s) at %s; reinstall with --force to replace them (existing files were left unchanged): %s", skill.Name, len(conflicts), targetDir, strings.Join(conflicts, ", "))
	}

	for _, relative := range files {
		content, err := fs.ReadFile(skill.Files, filepath.ToSlash(filepath.Join(skill.Root, relative)))
		if err != nil {
			return err
		}
		target := filepath.Join(targetDir, relative)
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return fmt.Errorf("create skill directory %s: %w", filepath.Dir(target), err)
		}
		if err := os.WriteFile(target, content, 0o600); err != nil {
			return fmt.Errorf("write %s: %w", target, err)
		}
	}
	absolute, err := filepath.Abs(filepath.Join(targetDir, "SKILL.md"))
	if err != nil {
		absolute = filepath.Join(targetDir, "SKILL.md")
	}
	if len(conflicts) > 0 {
		_, err = fmt.Fprintf(ioStreams.stdout, "installed %s -> %s (replaced %d modified file(s))\n", skill.Name, absolute, len(conflicts))
	} else {
		_, err = fmt.Fprintf(ioStreams.stdout, "installed %s -> %s\n", skill.Name, absolute)
	}
	return err
}

func (s embeddedSkill) relativeFiles() ([]string, error) {
	var files []string
	var walk func(dir string) error
	walk = func(dir string) error {
		items, err := fs.ReadDir(s.Files, dir)
		if err != nil {
			return err
		}
		for _, item := range items {
			full := filepath.ToSlash(filepath.Join(dir, item.Name()))
			if item.IsDir() {
				if err := walk(full); err != nil {
					return err
				}
				continue
			}
			relative, err := filepath.Rel(s.Root, filepath.FromSlash(full))
			if err != nil {
				return err
			}
			files = append(files, relative)
		}
		return nil
	}
	if err := walk(s.Root); err != nil {
		return nil, err
	}
	sort.Strings(files)
	return files, nil
}
