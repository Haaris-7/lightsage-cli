package commands

import (
	"os"
	"regexp"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/draft"
	"github.com/spf13/cobra"
)

var yesAnswer = regexp.MustCompile(`(?i)^y(es)?$`)

// markReviewed marks the config reviewed: the user has seen it and agreed to its commands.
func markReviewed(configPath string) error {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil
	}
	if text := string(data); draft.IsUnreviewed(text) {
		return os.WriteFile(configPath, []byte(draft.MarkReviewed(text)), 0o644)
	}
	return nil
}

// hostCommandConfirmer says whether the config's host commands may run: ones approved before for this
// config run without asking; the rest are shown and asked about on a terminal, and need --yes otherwise.
// An unreviewed (agent-written) config has every command asked about.
func hostCommandConfirmer(cmd *cobra.Command, g globals, yes bool, d Deps) draft.Confirm {
	return func(commands []draft.HostCommand, configText string) (bool, error) {
		pending := draft.UnapprovedCommands(g.cwd, g.configPath(), commands, configText)
		if len(pending) > 0 && !yes {
			lines := []string{}
			for _, c := range pending {
				kind := "MCP server"
				if c.Kind == "cli" {
					kind = "CLI help"
				}
				lines = append(lines, "  "+kind+": "+c.Command)
			}
			unreviewed := ""
			if draft.IsUnreviewed(configText) {
				unreviewed = " (written by an agent and not reviewed yet)"
			}
			head := g.configName() + unreviewed + " would run these commands on this machine:"
			if !d.StdinTTY {
				return false, usageError("%s\n%s\nCheck them, then pass --yes to run them.", head, strings.Join(lines, "\n"))
			}
			info(cmd, "%s\n%s", head, strings.Join(lines, "\n"))
			answer, _ := askLine(cmd, d, "Run them? [y/N] ")
			if !yesAnswer.MatchString(answer) {
				info(cmd, "Skipping them.")
				return false, nil
			}
		}
		if err := draft.SaveApprovals(g.cwd, g.configPath(), commands); err != nil {
			return false, err
		}
		return true, markReviewed(g.configPath())
	}
}
