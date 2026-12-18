package commands

import (
	"fmt"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/config"
	"github.com/lightsagehq/lightsage-cli/internal/local/report"
	"github.com/lightsagehq/lightsage-cli/internal/local/run"
	"github.com/lightsagehq/lightsage-cli/internal/local/store"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
	"github.com/spf13/cobra"
)

type change struct {
	ItemID string `json:"itemId"`
	Name   string `json:"name,omitempty"`
	Change string `json:"change"`
	Misses int    `json:"misses"`
	Total  int    `json:"total"`
}

func changes(before, after types.Scorecard) []change {
	old := map[string]types.ItemScore{}
	for _, i := range before.Items {
		if i.Kind == types.Experience {
			old[i.ItemID] = i
		}
	}
	out := []change{}
	for _, item := range after.Items {
		if item.Kind != types.Experience {
			continue
		}
		prior, had := old[item.ItemID]
		wasFailing := had && prior.Misses > 0
		c := ""
		switch {
		case wasFailing && item.Misses == 0:
			c = "fixed"
		case !wasFailing && item.Misses > 0:
			c = "new"
		case wasFailing:
			c = "still"
		default:
			continue
		}
		out = append(out, change{ItemID: item.ItemID, Name: item.Name, Change: c, Misses: item.Misses, Total: item.Total})
	}
	return out
}

func runCompare(cmd *cobra.Command, args []string, d Deps) error {
	g := globalsOf(cmd, d)
	before, after, err := store.At(g.cwd).ComparePair(first(args), second(args))
	if err != nil {
		return storeError(err)
	}
	b, a := before.Scorecard, after.Scorecard
	text := fmt.Sprintf("%s\n\nBefore: %s   After: %s", report.RenderCompare(b, a, report.ColorEnabled(isTerminal(cmd.OutOrStdout()), lookupEnv)), before.Session.ID, after.Session.ID)
	return emit(cmd, map[string]any{
		"before":  map[string]any{"sessionId": before.Session.ID, "experience": b.Scores[types.Experience]},
		"after":   map[string]any{"sessionId": after.Session.ID, "experience": a.Scores[types.Experience]},
		"changes": changes(b, a),
	}, text)
}

func runJudge(cmd *cobra.Command, args []string, d Deps) error {
	g := globalsOf(cmd, d)
	loaded, err := loadRunConfig(g)
	if err != nil {
		return err
	}
	st := store.At(g.cwd)
	id := first(args)
	if id == "" {
		if id, err = latestSession(st); err != nil {
			return err
		}
		if id == "" {
			return usageError("No runs to judge yet. Run lightsage check or lightsage eval run first")
		}
	}
	session, err := st.ReadSession(id)
	if err != nil {
		return storeError(err)
	}
	agent, _ := cmd.Flags().GetString("agent")
	if agent == "" {
		agent = string(session.JudgeAgent)
	}
	var requested []string
	if agent != "" {
		requested = []string{agent}
	}
	runner, _, selected, err := ready(cmd.Context(), cmd, requested, loaded.Config.Agents, d, run.JudgeTimeout)
	if err != nil {
		return err
	}
	judgeAgent := selected[0]
	tracker := run.NewBoxTracker(runner)
	stop := func() {}
	if d.HandleSignals {
		stop = run.OnInterrupt(tracker.CloseAll, run.InterruptOptions{})
	}
	defer func() {
		stop()
		tracker.CloseAll()
	}()
	runID := second(args)
	what := "session " + id
	if runID != "" {
		what = runID
	}
	info(cmd, "Judging %s with %s…", what, judgeAgent.ID)
	card, _, err := run.RejudgeSession(cmd.Context(), run.RejudgeOptions{
		Config: loaded.Config, Store: st, SessionID: id, RunID: runID,
		Judge:    run.AgentJudge(tracker, d.Image, judgeAgent, 0),
		Progress: run.StreamProgress(cmd.ErrOrStderr(), isTerminal(cmd.ErrOrStderr()) && !hasEnv("NO_COLOR")),
	})
	if err != nil {
		if strings.HasPrefix(err.Error(), "No run ") {
			return usageError("%s", err.Error())
		}
		return err
	}
	dir, _ := st.SessionDir(id)
	return printScorecard(cmd, card, g.rel(dir))
}

func runValidate(cmd *cobra.Command, _ []string, d Deps) error {
	g := globalsOf(cmd, d)
	loaded, err := config.Load(g.configPath(), g.allowOutside)
	if config.IsNotExist(err) {
		return usageError("No %s here. Run `lightsage draft` to write one", g.configName())
	}
	if err != nil {
		return err
	}
	errs := loaded.Errors()
	valid := loaded.Config != nil && len(errs) == 0
	summary := g.rel(loaded.Path) + " is valid"
	if !valid {
		summary = fmt.Sprintf("%s has %d error%s", g.rel(loaded.Path), len(errs), plural(len(errs)))
	}
	lines := []string{summary}
	for _, i := range loaded.Issues {
		lines = append(lines, config.FormatIssue(i))
	}
	issues := loaded.Issues
	if issues == nil {
		issues = []types.ConfigIssue{}
	}
	if err := emit(cmd, map[string]any{"valid": valid, "path": loaded.Path, "issues": issues}, strings.Join(lines, "\n")); err != nil {
		return err
	}
	if !valid {
		return &Error{Code: ExitUsage, msg: summary, rendered: true}
	}
	return nil
}
