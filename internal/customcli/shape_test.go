package customcli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	generatedcli "github.com/lightsagehq/lightsage-cli/internal/cli"
	"github.com/lightsagehq/lightsage-cli/internal/config"
	"github.com/lightsagehq/lightsage-cli/internal/output"
	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestNewRootCommandUsesCLIMetadata(t *testing.T) {
	root, err := NewRootCommand()
	require.NoError(t, err)

	require.Equal(t, cliShortDescription, root.Short)
	require.Equal(t, cliLongDescription, root.Long)
	require.Equal(t, "lightsage", root.Name())
	require.NotContains(t, root.Short, "Lightsage Public API")
	require.NotNil(t, root.PersistentFlags().Lookup(canonicalAPIKeyFlag))

	var usage bytes.Buffer
	require.NoError(t, EmitUsage(root, root, &usage))
	require.Contains(t, usage.String(), `about "`+cliShortDescription+`"`)
	require.NotContains(t, usage.String(), "Lightsage Public API")
	require.Contains(t, usage.String(), `name "lightsage"`)
	require.Contains(t, usage.String(), `file "~/.config/lightsage/config.yaml"`)
	require.Contains(t, usage.String(), `--lightsage-api-key-auth`)
}

func TestNewRootCommandShapesCurrentGeneratedCommands(t *testing.T) {
	root, err := NewRootCommand()
	require.NoError(t, err)

	for _, path := range [][]string{
		{"agents", "list"},
		{"evals", "run"},
		{"evals", "configurations", "create"},
		{"mcp-servers", "list"},
		{"prompts", "runs", "list"},
		{"prompts", "topics", "list"},
		{"prompts", "topics", "create"},
		{"agent-preference", "evals", "list"},
		{"agent-preference", "evals", "create"},
		{"agent-preference", "evals", "results", "list"},
		{"agent-preference", "competitors", "list"},
		{"agent-preference", "head-to-head", "retrieve"},
		{"repositories", "list"},
		{"site-audits", "retrieve"},
		{"status", "get"},
	} {
		_, err := findCommand(root, path)
		require.NoError(t, err, "command path %v should exist", path)
	}
}

func TestNewRootCommandUsesRepeatableSingularJudgeFlag(t *testing.T) {
	root, err := NewRootCommand()
	require.NoError(t, err)

	cmd, err := findCommand(root, []string{"evals", "run"})
	require.NoError(t, err)

	judgeFlag := cmd.Flags().Lookup("judge")
	require.NotNil(t, judgeFlag)
	require.Equal(t, "judge", judgeFlag.Name)
	require.Equal(t, "j", judgeFlag.Shorthand)
	require.Same(t, judgeFlag, cmd.Flags().Lookup("judges"))

	require.NoError(t, cmd.Flags().Set("judge", "The task succeeds"))
	require.NoError(t, cmd.Flags().Set("judge", "The tests pass"))
	judges, err := cmd.Flags().GetStringArray("judges")
	require.NoError(t, err)
	require.Equal(t, []string{"The task succeeds", "The tests pass"}, judges)

	var help bytes.Buffer
	cmd.SetOut(&help)
	require.NoError(t, cmd.Help())
	require.Contains(t, help.String(), "-j, --judge")
	require.Contains(t, help.String(), "Repeat --judge to provide multiple judges.")
	require.NotContains(t, help.String(), "--judge --judge")
	require.NotContains(t, help.String(), "--judges")

	var usage bytes.Buffer
	require.NoError(t, EmitUsage(root, cmd, &usage))
	require.Contains(t, usage.String(), `-j --judge <judge>`)
	require.NotContains(t, usage.String(), "--judges")
}

func TestEvalRunFriendlyFlagsSerializeCanonicalRequest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	config.Reset()
	output.ResetAgentMode()
	t.Cleanup(func() {
		config.Reset()
		output.ResetAgentMode()
	})

	mcpPath := filepath.Join(t.TempDir(), "mcp.json")
	require.NoError(t, os.WriteFile(mcpPath, []byte(`{
  "lightsage": {
    "type": "http",
    "url": "https://mcp.lightsage.com/mcp",
    "headers": {"X-Lightsage-Api-Key": "${LIGHTSAGE_API_KEY}"}
  }
}`), 0o600))

	root, err := NewRootCommand()
	require.NoError(t, err)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{
		"evals", "run",
		"--prompt", "First prompt",
		"--prompt", "Second prompt",
		"--judge", "The workflow succeeds",
		"--agent", "codex:gpt-5-4",
		"--agent", "claude-code:claude-opus-4-8",
		"--cli", "230f0c71-ed91-4a4a-9932-9cef267411bc",
		"--cli", "brew install lightsagehq/tools/lightsage",
		"--mcp", "550e8400-e29b-41d4-a716-446655440000",
		"--mcp", "@" + mcpPath,
		"--setup-command", "npm install",
		"--setup-command", "npm run db:migrate",
		"--cleanup-command", "npm run db:cleanup",
		"--env", "LIGHTSAGE_API_KEY=test-secret",
		"--skill", "resend/resend-skills",
		"--runs", "2",
		"--dry-run",
		"--no-interactive",
		"--output-format", "json",
	})

	require.NoError(t, root.Execute())
	body := dryRunBody(t, stdout.String(), stderr.String())
	require.Equal(t, []any{"First prompt", "Second prompt"}, body["prompts"])
	require.Equal(t, []any{"The workflow succeeds"}, body["judges"])
	require.Equal(t, []any{"codex:gpt-5-4", "claude-code:claude-opus-4-8"}, body["agent"])
	require.Equal(t, float64(2), body["runs"])
	require.Equal(t, []any{
		"230f0c71-ed91-4a4a-9932-9cef267411bc",
		"brew install lightsagehq/tools/lightsage",
	}, body["clis"])
	require.Equal(t, []any{
		map[string]any{"id": "550e8400-e29b-41d4-a716-446655440000"},
		map[string]any{
			"name": "lightsage",
			"type": "http",
			"url":  "https://mcp.lightsage.com/mcp",
			"headers": map[string]any{
				"X-Lightsage-Api-Key": "${LIGHTSAGE_API_KEY}",
			},
		},
	}, body["mcps"])
	require.Equal(t, []any{"npm install", "npm run db:migrate"}, body["setup_commands"])
	require.Equal(t, []any{"npm run db:cleanup"}, body["cleanup_commands"])
	require.Equal(t, []any{"resend/resend-skills"}, body["skills"])
	require.Equal(t, "[REDACTED]", body["env"])
}

func TestEvalCreateFriendlyFlagsSerializeCanonicalRequest(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	config.Reset()
	output.ResetAgentMode()
	t.Cleanup(func() {
		config.Reset()
		output.ResetAgentMode()
	})

	root, err := NewRootCommand()
	require.NoError(t, err)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{
		"evals", "create",
		"--name", "Simulation",
		"--prompt", "First prompt",
		"--prompt", "Second prompt",
		"--judge", "The workflow succeeds",
		"--agent", "codex:gpt-5-4",
		"--cli", "brew install lightsagehq/tools/lightsage",
		"--mcp", `{"name":"lightsage","type":"http","url":"https://mcp.lightsage.com/mcp"}`,
		"--setup-command", "npm install",
		"--cleanup-command", "npm run db:cleanup",
		"--runs", "2",
		"--tag", "smoke-test",
		"--dry-run",
		"--no-interactive",
		"--output-format", "json",
	})

	require.NoError(t, root.Execute())
	body := dryRunBody(t, stdout.String(), stderr.String())
	require.Equal(t, "Simulation", body["name"])
	require.Equal(t, []any{"First prompt", "Second prompt"}, body["prompts"])
	require.Equal(t, []any{"The workflow succeeds"}, body["judges"])
	require.Equal(t, []any{"codex:gpt-5-4"}, body["agent"])
	require.Equal(t, []any{"brew install lightsagehq/tools/lightsage"}, body["clis"])
	require.Equal(t, []any{"npm install"}, body["setup_commands"])
	require.Equal(t, []any{"npm run db:cleanup"}, body["cleanup_commands"])
	require.Equal(t, []any{"smoke-test"}, body["tags"])
}

func TestPromptsRunUsesRepeatableAgentFlag(t *testing.T) {
	root, err := NewRootCommand()
	require.NoError(t, err)
	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{
		"prompts", "run",
		"--agent", "claude-code:claude-opus-5-5",
		"--agent", "codex:gpt-6-1-sol",
		"--dry-run",
		"--no-interactive",
		"--output-format", "json",
	})

	require.NoError(t, root.Execute())
	body := dryRunBody(t, stdout.String(), stderr.String())
	require.Equal(t, []any{"claude-code:claude-opus-5-5", "codex:gpt-6-1-sol"}, body["agent"])
}

func TestEvalFriendlyFlagsRejectDuplicateResources(t *testing.T) {
	root, err := NewRootCommand()
	require.NoError(t, err)
	cmd, err := findCommand(root, []string{"evals", "run"})
	require.NoError(t, err)

	require.NoError(t, cmd.Flags().Set("cli", "brew install example"))
	require.ErrorContains(t, cmd.Flags().Set("cli", "brew install example"), "duplicate value")
	require.NoError(t, cmd.Flags().Set("mcp", `{"name":"example","type":"http","url":"https://example.com/mcp"}`))
	require.ErrorContains(t, cmd.Flags().Set("mcp", `{"name":"example","type":"sse","url":"https://example.com/sse"}`), "duplicate value")
	require.NoError(t, cmd.Flags().Set("setup-command", "npm install"))
	require.ErrorContains(t, cmd.Flags().Set("setup-command", "npm install"), "duplicate value")
}

func TestEvalLifecycleCommandFlagsAreRepeatableAndSingular(t *testing.T) {
	root, err := NewRootCommand()
	require.NoError(t, err)

	for _, path := range [][]string{{"evals", "create"}, {"evals", "run"}} {
		cmd, err := findCommand(root, path)
		require.NoError(t, err)

		var help bytes.Buffer
		cmd.SetOut(&help)
		require.NoError(t, cmd.Help())
		require.Contains(t, help.String(), "--setup-command")
		require.Contains(t, help.String(), "--cleanup-command")
		require.NotContains(t, help.String(), "--setup-commands")
		require.NotContains(t, help.String(), "--cleanup-commands")
	}
}

func dryRunBody(t *testing.T, stdout, stderr string) map[string]any {
	t.Helper()
	if output := strings.TrimSpace(stdout); output != "" {
		var envelope struct {
			Request struct {
				Body map[string]any `json:"body"`
			} `json:"request"`
		}
		require.NoError(t, json.Unmarshal([]byte(output), &envelope))
		return envelope.Request.Body
	}

	const prefix = "[DRY-RUN] Body:\n  "
	start := strings.Index(stderr, prefix)
	require.NotEqual(t, -1, start, stderr)
	start += len(prefix)
	end := strings.Index(stderr[start:], "\n[DRY-RUN] Network call skipped.")
	require.NotEqual(t, -1, end, stderr)

	var body map[string]any
	require.NoError(t, json.Unmarshal([]byte(stderr[start:start+end]), &body))
	return body
}

func TestNewRootCommandRemovesFlattenedGeneratedCommands(t *testing.T) {
	root, err := NewRootCommand()
	require.NoError(t, err)

	for _, path := range [][]string{
		{"eval-runs", "create"},
		{"evals", "configurations-create"},
		{"prompts", "runs-list"},
		{"prompts", "topics-create"},
		{"agent-preference", "evals-list"},
		{"agent-preference", "evals-results-list"},
		{"agent-preference", "head-to-head-retrieve"},
	} {
		_, err := findCommand(root, path)
		require.Error(t, err, "command path %v should have been moved", path)
	}
}

func TestNewRootCommandRemovesGeneratedV2Prefixes(t *testing.T) {
	root, err := NewRootCommand()
	require.NoError(t, err)

	walkCommands(root, func(cmd *cobra.Command) {
		require.NotContains(t, cmd.Name(), "v2-", "command %q should be version-neutral", cmd.CommandPath())
	})
}

func TestShortCommandNameCoversGroupsWithoutAList(t *testing.T) {
	cases := []struct{ group, name, want string }{
		{"prompts", "v2-prompts-list", "list"},
		{"prompts", "v2-prompt-runs-create", "runs-create"},
		{"evals", "v2-eval-runs-cancel", "runs-cancel"},
		{"status", "v2-auth-status-get", "auth-status-get"},
		{"plugin-evals", "v2-plugin-evals-results-list", "results-list"},
		// A group added to the API later needs no change here.
		{"widgets", "v2-widgets-retrieve", "retrieve"},
		{"widgets", "v2-widgets-", "widgets-"},
		{"prompts", "list", ""},
		{"prompts", "v2-", ""},
	}
	for _, tc := range cases {
		require.Equal(t, tc.want, shortCommandName(tc.group, tc.name), "%s %s", tc.group, tc.name)
	}
}

func runRoot(t *testing.T, args ...string) (string, error) {
	t.Helper()
	root, err := NewRootCommand()
	require.NoError(t, err)
	var out bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&out)
	err = generatedcli.ExecuteRoot(context.Background(), root, args)
	return out.String(), err
}

func TestHelpNamesLocalAndGeneratedCommands(t *testing.T) {
	for _, args := range [][]string{{"help", "check"}, {"help", "eval", "add"}, {"help", "prompts"}, {"help", "agents"}} {
		out, err := runRoot(t, args...)
		require.NoError(t, err, "%v", args)
		require.Contains(t, out, "Usage:", "%v", args)
		require.Contains(t, out, "lightsage "+strings.Join(args[1:], " "), "%v", args)
	}
}

func TestVersionEndsWithNewline(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"version", "--agent-mode"}, {"version", "-o", "json"}} {
		out, err := runRoot(t, args...)
		require.NoError(t, err, "%v", args)
		require.True(t, strings.HasSuffix(out, "\n") && !strings.HasSuffix(out, "\n\n"), "%v: %q", args, out)
	}
}
