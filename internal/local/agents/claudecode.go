package agents

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/adapters"
	"github.com/lightsagehq/lightsage-cli/internal/local/runner/docker"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

const (
	ClaudeKeychainService   = "Claude Code-credentials"
	ClaudeMCPPath           = LightsageBoxDir + "/claude-mcp.json"
	ClaudeKeyHelp           = "Create a key at https://platform.claude.com/settings/keys and set ANTHROPIC_API_KEY"
	ClaudeSubscriptionLogin = "claude-subscription"
)

// Anthropic's terms (https://code.claude.com/docs/en/legal-and-compliance) don't let tools collect or
// forward Claude.ai credentials, which running it in our container would need.
const ClaudeSubscriptionNotAllowed = "Lightsage doesn't pass your Claude login into its container, so it runs Claude Code only on an API key. " + ClaudeKeyHelp

// KeychainLookup reports whether the macOS Keychain has an item for service, without reading its secret.
type KeychainLookup func(ctx context.Context, service string) bool

func HasKeychainItem(ctx context.Context, service string) bool {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, "security", "find-generic-password", "-s", service).Run() == nil
}

func claudeSubscription(source string) *types.AgentCredentials {
	return &types.AgentCredentials{Source: source, Logins: []string{ClaudeSubscriptionLogin}}
}

func ClaudeMCPJSON(servers []types.MCPServer) string {
	mcp := map[string]any{}
	for _, s := range servers {
		if s.Transport == "stdio" {
			mcp[s.Name] = map[string]any{"type": "stdio", "command": s.Command, "args": nonNil(s.Args), "env": nonNilMap(s.Env)}
		} else {
			mcp[s.Name] = map[string]any{"type": "http", "url": s.URL, "headers": nonNilMap(s.Headers)}
		}
	}
	return mustJSON(map[string]any{"mcpServers": mcp})
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func nonNilMap(v map[string]string) map[string]string {
	if v == nil {
		return map[string]string{}
	}
	return v
}

func NewClaudeCode(keychain KeychainLookup) *Driver {
	if keychain == nil {
		keychain = HasKeychainItem
	}
	return &Driver{
		Harness:      types.ClaudeCode,
		Label:        "Claude Code",
		DefaultModel: DefaultModel[types.ClaudeCode],
		SkillsDir:    docker.BoxHome + "/.claude/skills",
		Adapter:      func([]string) types.Adapter { return adapters.ClaudeCode },
		SignIn:       ClaudeKeyHelp + " (Lightsage doesn't pass your Claude login into its container)",
		FindCredentials: func(ctx context.Context, host types.HostEnv) (*types.AgentCredentials, error) {
			if key := envValue(host, "ANTHROPIC_API_KEY"); key != "" {
				return &types.AgentCredentials{Source: "ANTHROPIC_API_KEY", Env: map[string]string{"ANTHROPIC_API_KEY": key}, Logins: []string{"anthropic-key"}}, nil
			}
			// A Claude login is only noted, never read, so `agents` and `doctor` can say why it can't run.
			if envValue(host, "CLAUDE_CODE_OAUTH_TOKEN") != "" {
				return claudeSubscription("CLAUDE_CODE_OAUTH_TOKEN"), nil
			}
			configDir := envValue(host, "CLAUDE_CONFIG_DIR")
			if configDir == "" {
				configDir = filepath.Join(host.Home, ".claude")
			}
			file := filepath.Join(configDir, ".credentials.json")
			if _, err := os.Stat(file); err == nil {
				return claudeSubscription(DisplayPath(host, file)), nil
			}
			if host.Platform == "darwin" && envValue(host, "LIGHTSAGE_NO_KEYCHAIN") == "" && keychain(ctx, ClaudeKeychainService) {
				return claudeSubscription(fmt.Sprintf("macOS Keychain (%s)", ClaudeKeychainService)), nil
			}
			return nil, nil
		},
		Invocation: func(in types.InvocationInput) types.Invocation {
			files := []types.BoxFile{{Path: PromptPath, Data: []byte(in.Prompt)}}
			if in.NoTools {
				cmd := strings.Join([]string{
					"cd " + ShellQuote(in.Workdir),
					strings.Join([]string{
						"claude -p --output-format stream-json --verbose",
						"--model " + ShellQuote(in.Model),
						`--tools "" --strict-mcp-config --permission-mode dontAsk`,
						"< " + PromptPath,
					}, " "),
				}, "\n")
				return types.Invocation{Command: cmd, Files: files}
			}
			parts := []string{"claude -p --output-format stream-json --verbose", "--model " + ShellQuote(in.Model), "--permission-mode bypassPermissions"}
			if !in.WebSearch {
				parts = append(parts, "--disallowedTools WebSearch WebFetch")
			}
			parts = append(parts, `"$@" < `+PromptPath)
			cmd := strings.Join([]string{
				"cd " + ShellQuote(in.Workdir),
				"set --",
				fmt.Sprintf("if [ -f %s ]; then set -- --mcp-config %s --strict-mcp-config; fi", ClaudeMCPPath, ClaudeMCPPath),
				strings.Join(parts, " "),
			}, "\n")
			return types.Invocation{Command: cmd, Files: files}
		},
		MCPConfig: func(servers []types.MCPServer, _ string) []types.BoxFile {
			if len(servers) == 0 {
				return nil
			}
			return []types.BoxFile{{Path: ClaudeMCPPath, Data: []byte(ClaudeMCPJSON(servers)), Secret: true}}
		},
		Supports: func(model string, creds *types.AgentCredentials) error {
			if creds != nil && slices.Contains(creds.Logins, ClaudeSubscriptionLogin) {
				return errors.New(ClaudeSubscriptionNotAllowed)
			}
			if ModelVendor(model) != "anthropic" {
				return fmt.Errorf("Claude Code runs Claude models only, not %s", model)
			}
			return nil
		},
	}
}
