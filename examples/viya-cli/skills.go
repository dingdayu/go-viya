package main

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

//go:embed skills/clinical-stats/SKILL.md
var clinicalStatsSkill []byte

type embeddedSkill struct {
	Name        string
	Description string
	Content     []byte
}

var embeddedSkills = []embeddedSkill{
	{
		Name:        "clinical-stats",
		Description: "Run and debug SAS clinical statistical programs with auditable artifacts.",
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
		Short: "List bundled skills",
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, skill := range embeddedSkills {
				if _, err := fmt.Fprintf(ioStreams.stdout, "%s\t%s\n", skill.Name, skill.Description); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

func newSkillsInstallCommand(ioStreams cliIO) *cobra.Command {
	var dir string
	var force bool
	cmd := &cobra.Command{
		Use:   "install",
		Short: "Install bundled skills into a skills directory",
		Example: `  viya-cli skills install --dir ./skills
  viya-cli skills install --dir ~/.config/opencode/skills
  viya-cli skills install --dir .claude/skills --force`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if dir == "" {
				dir = "skills"
			}
			for _, skill := range embeddedSkills {
				targetDir := filepath.Join(dir, skill.Name)
				if err := os.MkdirAll(targetDir, 0o700); err != nil {
					return fmt.Errorf("create skill directory %s: %w", targetDir, err)
				}
				target := filepath.Join(targetDir, "SKILL.md")
				if !force {
					if _, err := os.Stat(target); err == nil {
						return fmt.Errorf("%s already exists; use --force to overwrite", target)
					}
				}
				if err := os.WriteFile(target, skill.Content, 0o600); err != nil {
					return fmt.Errorf("write %s: %w", target, err)
				}
				if _, err := fmt.Fprintf(ioStreams.stdout, "installed %s -> %s\n", skill.Name, target); err != nil {
					return err
				}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&dir, "dir", "skills", "Destination skills directory")
	cmd.Flags().BoolVar(&force, "force", false, "Overwrite an existing skill file")
	return cmd
}
