package commands

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/draft"
	"github.com/spf13/cobra"
)

// writeBriefInstead writes the draft brief when no agent can draft lightsage.yaml here, and says what to do.
func writeBriefInstead(cmd *cobra.Command, g globals, domain string, d Deps, why error) error {
	prepared, err := prepare(cmd.Context(), cmd, g, domain, draftFlags{}, d)
	if err != nil {
		return err
	}
	briefPath, err := draft.WriteBrief(g.cwd, prepared.Brief)
	if err != nil {
		return err
	}
	text := strings.Join([]string{
		fmt.Sprintf("No %s yet, and no agent can draft it here:", g.configName()),
		why.Error(),
		"",
		summaryCounts(prepared.Summary),
		fmt.Sprintf("Wrote %s. Ask your coding agent to follow it and write %s, review the file, then run lightsage check again.", g.rel(briefPath), g.configName()),
		"For CLI, API or MCP details, run lightsage draft with --cli, --openapi or --mcp.",
	}, "\n")
	if err := emit(cmd, map[string]any{"drafted": false, "briefPath": briefPath, "kinds": prepared.Kinds, "summary": prepared.Summary, "error": why.Error()}, text); err != nil {
		return err
	}
	code, _ := ExitCode(why)
	if code == 0 {
		code = ExitSetup
	}
	return &Error{Code: code, msg: why.Error(), rendered: true}
}

func runCheck(cmd *cobra.Command, args []string, d Deps) error {
	g := globalsOf(cmd, d)
	f, err := runFlagsOf(cmd)
	if err != nil {
		return err
	}
	yes, _ := cmd.Flags().GetBool("yes")
	agent, _ := cmd.Flags().GetString("agent")
	domain := first(args)
	if f.upload {
		if err := canUpload(cmd, d, true); err != nil {
			return err
		}
	}

	if _, err := os.Stat(g.configPath()); errors.Is(err, os.ErrNotExist) {
		if !yes && !d.StdinTTY {
			return setupError("No %s here. Run lightsage draft to write one, or add %s yourself, then run lightsage check again. To draft and run in one go, pass --yes.", g.configName(), g.configName())
		}
		if agent == "" && len(f.agents) > 0 {
			agent = f.agents[0]
		}
		text, err := draftWithAgent(cmd.Context(), cmd, g, domain, agent, draftFlags{yes: yes}, d)
		if err != nil {
			if code, _ := ExitCode(err); code == ExitSetup {
				return writeBriefInstead(cmd, g, domain, d, err)
			}
			return err
		}
		if machine(cmd) {
			fmt.Fprint(cmd.ErrOrStderr(), text)
		} else {
			fmt.Fprintf(cmd.OutOrStdout(), "\n%s\n", strings.TrimRight(text, "\n"))
		}
		if !yes {
			if _, ok := askLine(cmd, d, fmt.Sprintf("Review %s above. Press Enter to run, or Ctrl-C to stop. ", g.configName())); !ok {
				return &Error{Code: ExitInterrupt, rendered: true}
			}
		}
		if err := markReviewed(g.configPath()); err != nil {
			return err
		}
	}

	loaded, err := loadRunConfig(g)
	if err != nil {
		return err
	}
	full, _ := cmd.Flags().GetBool("full")
	command := "check"
	if full {
		command = "check --full"
	}
	return executeRuns(cmd.Context(), cmd, execution{command: command, loaded: loaded, sel: selection{quick: !full}, flags: f, g: g}, d)
}

func newCheckCmd(d *Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check [domain]",
		Short: "Run every prompt and eval in lightsage.yaml on your own coding agents and print the scorecard",
		Long: `Run every prompt and eval in lightsage.yaml on your own coding agents, in Docker, and print the scorecard.

With no lightsage.yaml, the first signed-in agent drafts one first (or the one --agent names); outside a
terminal this needs --yes.
A quick check (the default) runs a few prompts and evals on one agent, one sample each, in minutes.
--full runs every prompt and eval on every agent lightsage.yaml lists (or every signed-in agent) with
its samples.

Exit codes: 0 passed, 1 a --fail-on threshold failed, 2 usage or config error, 3 setup error
(Docker, image or agent login), 130 interrupted.`,
		Args: usageArgs(cobra.MaximumNArgs(1)),
		RunE: runE(d, runCheck),
	}
	addRunFlags(cmd)
	cmd.Flags().String("agent", "", "when there's no lightsage.yaml, have this agent draft it (default: the first signed-in agent)")
	cmd.Flags().Bool("full", false, "run every prompt and eval on every agent, with lightsage.yaml's samples")
	cmd.Flags().BoolP("yes", "y", false, "run without stopping to review a newly drafted lightsage.yaml")
	return cmd
}
