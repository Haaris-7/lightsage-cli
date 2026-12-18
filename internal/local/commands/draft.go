package commands

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/config"
	"github.com/lightsagehq/lightsage-cli/internal/local/draft"
	"github.com/lightsagehq/lightsage-cli/internal/local/readers"
	"github.com/lightsagehq/lightsage-cli/internal/local/run"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
	"github.com/spf13/cobra"
)

type draftFlags struct {
	agent       string
	force       bool
	kinds       []types.EvalKind
	cli         []string
	openapi     []string
	mcp         []string
	mcpTokenEnv string
	mcpEnv      []string
	skills      []string
	docs        []string
	print       bool
	template    bool
	yes         bool
}

var urlStart = regexp.MustCompile(`^https?://`)

func kindsOf(values []string) ([]types.EvalKind, error) {
	out := []types.EvalKind{}
	for _, v := range values {
		for _, k := range strings.Split(v, ",") {
			k = strings.TrimSpace(k)
			if k == "" {
				continue
			}
			if !slices.Contains(types.EvalKinds, types.EvalKind(k)) {
				return nil, usageError("--kind %q: use one of %s", k, kindList())
			}
			out = append(out, types.EvalKind(k))
		}
	}
	return out, nil
}

func kindList() string {
	names := []string{}
	for _, k := range types.EvalKinds {
		names = append(names, string(k))
	}
	return join(names)
}

func inputsFrom(domain string, f draftFlags) readers.ProductInputs {
	in := readers.ProductInputs{Domain: domain, CLI: f.cli, OpenAPI: f.openapi, Skills: f.skills}
	for _, target := range f.mcp {
		if urlStart.MatchString(target) {
			in.MCP = append(in.MCP, readers.MCPTarget{URL: target, TokenEnv: f.mcpTokenEnv})
		} else {
			in.MCP = append(in.MCP, readers.MCPTarget{Command: target, Env: f.mcpEnv})
		}
	}
	if len(f.docs) > 0 {
		docs := &readers.DocsInputs{}
		for _, d := range f.docs {
			if docs.URL == "" && urlStart.MatchString(d) {
				docs.URL = d
			} else {
				docs.Files = append(docs.Files, d)
			}
		}
		in.Docs = docs
	}
	return in
}

func summaryCounts(s readers.ProductSummary) string {
	parts := []string{}
	for _, c := range s.CLI {
		parts = append(parts, fmt.Sprintf("%d commands from `%s`", len(c.Commands), c.Name))
	}
	for _, o := range s.OpenAPI {
		parts = append(parts, fmt.Sprintf("%d API operations", len(o.Operations)))
	}
	for _, m := range s.MCP {
		parts = append(parts, fmt.Sprintf("%d MCP tools", len(m.Tools)))
	}
	if len(s.Skills) > 0 {
		parts = append(parts, fmt.Sprintf("%d Skills", len(s.Skills)))
	}
	if len(s.Docs) > 0 {
		parts = append(parts, fmt.Sprintf("%d docs pages", len(s.Docs)))
	}
	if len(parts) == 0 {
		return "Nothing to read automatically; the brief asks your agent to look at the product itself."
	}
	return "Read " + join(parts) + "."
}

func prepare(ctx context.Context, cmd *cobra.Command, g globals, domain string, f draftFlags, d Deps) (draft.Prepared, error) {
	read := d.Read
	if read.Dir == "" {
		read.Dir = g.cwd
	}
	if read.Getenv == nil {
		read.Getenv = getenv(d)
	}
	return draft.Prepare(ctx, draft.PrepareOptions{
		Read: read, Inputs: inputsFrom(domain, f), Kinds: f.kinds, ConfigPath: g.configPath(),
		Confirm: hostCommandConfirmer(cmd, g, f.yes, d), AllowOutside: g.allowOutside,
	})
}

// draftWithAgent has agentID write lightsage.yaml in a container, saves it and returns its text.
func draftWithAgent(ctx context.Context, cmd *cobra.Command, g globals, domain, agentID string, f draftFlags, d Deps) (string, error) {
	var requested []string
	if agentID != "" {
		requested = []string{agentID}
	}
	runner, _, selected, err := ready(ctx, cmd, requested, nil, d, run.DraftTimeout)
	if err != nil {
		return "", err
	}
	agent := selected[0]
	info(cmd, "Reading the product…")
	prepared, err := prepare(ctx, cmd, g, domain, f, d)
	if err != nil {
		return "", err
	}
	if _, err := draft.WriteBrief(g.cwd, prepared.Brief); err != nil {
		return "", err
	}
	info(cmd, "Drafting %s with %s in a container. This takes a few minutes…", g.configName(), agent.ID)
	text, err := run.DraftWithAgent(ctx, run.AgentDraftOptions{Runner: runner, Image: d.Image, Agent: agent, Brief: prepared.Brief, HandleSignals: d.HandleSignals})
	if err != nil {
		return "", failure("%s", err.Error())
	}
	text = draft.MarkUnreviewed(text, string(agent.ID))
	if err := os.WriteFile(g.configPath(), []byte(text), 0o644); err != nil {
		return "", err
	}
	loaded := config.Parse(text, config.ParseOptions{BaseDir: dirOf(g.configPath()), AllowOutsidePaths: g.allowOutside})
	if errs := loaded.Errors(); len(errs) > 0 || loaded.Config == nil {
		lines := []string{fmt.Sprintf("Wrote %s, but it has errors:", g.configName())}
		for _, i := range loaded.Issues {
			if i.Severity == "error" {
				lines = append(lines, config.FormatIssue(i))
			}
		}
		return "", usageError("%s\nFix them, then run lightsage validate", strings.Join(lines, "\n"))
	}
	for _, i := range loaded.Issues {
		info(cmd, "%s", config.FormatIssue(i))
	}
	return text, nil
}

func draftFlagsOf(cmd *cobra.Command) (draftFlags, error) {
	f := draftFlags{}
	kinds, _ := cmd.Flags().GetStringSlice("kind")
	var err error
	if f.kinds, err = kindsOf(kinds); err != nil {
		return f, err
	}
	f.agent, _ = cmd.Flags().GetString("agent")
	f.force, _ = cmd.Flags().GetBool("force")
	f.cli, _ = cmd.Flags().GetStringArray("cli")
	f.openapi, _ = cmd.Flags().GetStringArray("openapi")
	f.mcp, _ = cmd.Flags().GetStringArray("mcp")
	f.mcpTokenEnv, _ = cmd.Flags().GetString("mcp-token-env")
	f.mcpEnv, _ = cmd.Flags().GetStringArray("mcp-env")
	f.skills, _ = cmd.Flags().GetStringArray("skill")
	f.docs, _ = cmd.Flags().GetStringArray("docs")
	f.print, _ = cmd.Flags().GetBool("print")
	f.template, _ = cmd.Flags().GetBool("template")
	f.yes, _ = cmd.Flags().GetBool("yes")
	return f, nil
}

func runDraft(cmd *cobra.Command, args []string, d Deps) error {
	g := globalsOf(cmd, d)
	f, err := draftFlagsOf(cmd)
	if err != nil {
		return err
	}
	domain := first(args)
	ctx := cmd.Context()
	if _, err := os.Stat(g.configPath()); err == nil && !f.print && !f.force {
		return usageError("%s already exists. Pass --force to draft a new one, or --print to see the brief", g.configName())
	}
	if f.agent != "" {
		text, err := draftWithAgent(ctx, cmd, g, domain, f.agent, f, d)
		if err != nil {
			return err
		}
		return emit(cmd, map[string]any{"configPath": g.configPath(), "config": text}, fmt.Sprintf("%s\n\nWrote %s. Review it, then run lightsage check.", strings.TrimRight(text, "\n"), g.configName()))
	}
	if !machine(cmd) && !f.print {
		info(cmd, "Reading the product…")
	}
	prepared, err := prepare(ctx, cmd, g, domain, f, d)
	if err != nil {
		return err
	}
	if f.print {
		if machine(cmd) {
			return emit(cmd, map[string]any{"brief": prepared.Brief, "instructions": draft.InstructionsForAgent(prepared.Brief, ""), "kinds": prepared.Kinds, "summary": prepared.Summary}, "")
		}
		_, err := fmt.Fprint(cmd.OutOrStdout(), prepared.Brief)
		return err
	}
	briefPath, err := draft.WriteBrief(g.cwd, prepared.Brief)
	if err != nil {
		return err
	}
	var templatePath any
	wrote := ""
	if f.template {
		yaml := draft.StarterYAML(draft.TemplateOptions{Domain: domain, Kinds: prepared.Kinds, Inputs: inputsFrom(domain, f)})
		if err := os.WriteFile(g.configPath(), []byte(yaml), 0o644); err != nil {
			return err
		}
		templatePath = g.configPath()
		wrote = " and a starter " + g.configName() + " with TODO placeholders"
	}
	lines := []string{summaryCounts(prepared.Summary)}
	for _, e := range prepared.Summary.Errors {
		lines = append(lines, fmt.Sprintf("Couldn't read %s %s: %s", e.Reader, e.Source, e.Message))
	}
	brief := g.rel(briefPath)
	lines = append(lines,
		fmt.Sprintf("Wrote %s%s.", brief, wrote),
		"",
		"Next, ask your coding agent:",
		fmt.Sprintf("  Follow %s to write %s, then run lightsage validate.", brief, g.configName()),
		"Or have an agent draft it here: lightsage draft --agent claude-code:claude-sonnet-5-5",
	)
	return emit(cmd, map[string]any{"briefPath": briefPath, "configPath": templatePath, "kinds": prepared.Kinds, "summary": prepared.Summary}, strings.Join(lines, "\n"))
}

func newDraftCmd(d *Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "draft [domain]",
		Short: "Read your product and write a brief for your coding agent to turn into lightsage.yaml",
		Args:  usageArgs(cobra.MaximumNArgs(1)),
		RunE:  runE(d, runDraft),
	}
	fl := cmd.Flags()
	fl.StringSlice("kind", nil, "eval kind to draft evals for (repeatable): "+kindList())
	fl.StringArray("cli", nil, "CLI command to crawl with --help (repeatable)")
	fl.StringArray("openapi", nil, "OpenAPI spec path or URL (repeatable)")
	fl.StringArray("mcp", nil, "stdio MCP server command or remote URL (repeatable)")
	fl.String("mcp-token-env", "", "env var holding the bearer token for remote MCP URLs")
	fl.StringArray("mcp-env", nil, "env var passed to stdio MCP servers (repeatable)")
	fl.StringArray("skill", nil, "folder with SKILL.md, or a folder of them (repeatable)")
	fl.StringArray("docs", nil, "docs files, folder or URL (repeatable)")
	fl.Bool("print", false, "print the brief instead of writing it")
	fl.Bool("template", false, "also write a starter lightsage.yaml with TODO placeholders")
	fl.String("agent", "", "have this agent write lightsage.yaml in a container, e.g. claude-code:claude-sonnet-5-5")
	fl.Bool("force", false, "overwrite an existing lightsage.yaml")
	fl.BoolP("yes", "y", false, "run the commands lightsage.yaml names on this machine without asking")
	return cmd
}
