package agents

import (
	"context"
	"errors"
	"fmt"
	"math"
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
	ClaudeKeychainService = "Claude Code-credentials"
	ClaudeMCPPath         = LightsageBoxDir + "/claude-mcp.json"
	ClaudeKeyHelp         = "Create a key at https://platform.claude.com/settings/keys and set ANTHROPIC_API_KEY"
	// ClaudeSubscriptionLogin marks a Claude.ai login (Keychain, .credentials.json or a setup-token).
	ClaudeSubscriptionLogin = "claude-subscription"
)

// ClaudeSubscriptionNotAllowed is why a Claude subscription login can't run. Anthropic's terms
// (https://code.claude.com/docs/en/legal-and-compliance) don't let tools collect or forward
// Claude.ai credentials, which running it in our container would need.
const ClaudeSubscriptionNotAllowed = "Lightsage doesn't pass your Claude login into its container, so it runs Claude Code only on an API key. " + ClaudeKeyHelp

// KeychainReader reads a macOS Keychain generic password; it returns "" when there is none.
type KeychainReader func(ctx context.Context, service string) string

func ReadKeychain(ctx context.Context, service string) string {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "security", "find-generic-password", "-s", service, "-w").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func claudeOAuth(j map[string]any) (string, *int64) {
	oauth, ok := j["claudeAiOauth"].(map[string]any)
	if !ok {
		return "", nil
	}
	token, _ := oauth["accessToken"].(string)
	if token == "" {
		return "", nil
	}
	if exp, ok := oauth["expiresAt"].(float64); ok && !math.IsInf(exp, 0) {
		ms := int64(exp)
		return token, &ms
	}
	return token, nil
}

func claudeTokenCredentials(source, token string, expires *int64) *types.AgentCredentials {
	return &types.AgentCredentials{Source: source, Env: map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": token}, ExpiresAt: expires, Logins: []string{ClaudeSubscriptionLogin}}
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

// NewClaudeCode builds the Claude Code driver; keychain defaults to the macOS `security` tool.
func NewClaudeCode(keychain KeychainReader) *Driver {
	if keychain == nil {
		keychain = ReadKeychain
	}
	return &Driver{
		Harness:      types.ClaudeCode,
		Label:        "Claude Code",
		DefaultModel: DefaultModel[types.ClaudeCode],
		SkillsDir:    docker.BoxHome + "/.claude/skills",
		Adapter:      func([]string) types.Adapter { return adapters.ClaudeCode },
		SignIn:       ClaudeKeyHelp + " (Lightsage doesn't pass your Claude login into its container)",
		// Subscription logins are still found, so `lightsage agents` and `doctor` can say why they can't run.
		FindCredentials: func(ctx context.Context, host types.HostEnv) (*types.AgentCredentials, error) {
			if key := envValue(host, "ANTHROPIC_API_KEY"); key != "" {
				return &types.AgentCredentials{Source: "ANTHROPIC_API_KEY", Env: map[string]string{"ANTHROPIC_API_KEY": key}, Logins: []string{"anthropic-key"}}, nil
			}
			if token := envValue(host, "CLAUDE_CODE_OAUTH_TOKEN"); token != "" {
				return claudeTokenCredentials("CLAUDE_CODE_OAUTH_TOKEN", token, nil), nil
			}
			configDir := envValue(host, "CLAUDE_CONFIG_DIR")
			if configDir == "" {
				configDir = filepath.Join(host.Home, ".claude")
			}
			file := filepath.Join(configDir, ".credentials.json")
			if token, exp := claudeOAuth(parseObject(readHostFile(file))); token != "" {
				return claudeTokenCredentials(DisplayPath(host, file), token, exp), nil
			}
			if host.Platform == "darwin" && envValue(host, "LIGHTSAGE_NO_KEYCHAIN") == "" {
				if token, exp := claudeOAuth(parseObject(keychain(ctx, ClaudeKeychainService))); token != "" {
					return claudeTokenCredentials(fmt.Sprintf("macOS Keychain (%s)", ClaudeKeychainService), token, exp), nil
				}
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
