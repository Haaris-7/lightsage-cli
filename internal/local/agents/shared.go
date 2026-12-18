package agents

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/runner/docker"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

const (
	LightsageBoxDir = docker.BoxHome + "/.lightsage"
	PromptPath      = LightsageBoxDir + "/prompt.md"
)

func ShellQuote(v string) string { return "'" + strings.ReplaceAll(v, "'", `'\''`) + "'" }

func envValue(host types.HostEnv, name string) string { return strings.TrimSpace(host.Env[name]) }

// readHostFile returns a host file's contents, or "" when it can't be read. Never logs the contents.
func readHostFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

func parseObject(text string) map[string]any {
	if text == "" {
		return nil
	}
	var v any
	if json.Unmarshal([]byte(text), &v) != nil {
		return nil
	}
	m, _ := v.(map[string]any)
	return m
}

var gptVersion = regexp.MustCompile(`^gpt-(\d+)-(\d+)(-|$)`)

// NativeModel maps a public model slug to the vendor's ID: gpt-6-1-terra → gpt-6.1-terra; Claude IDs are unchanged.
func NativeModel(model string) string {
	return gptVersion.ReplaceAllString(model, "gpt-$1.$2$3")
}

var oSeries = regexp.MustCompile(`^o\d`)

func ModelVendor(model string) string {
	switch {
	case strings.HasPrefix(model, "claude-"), strings.HasPrefix(model, "anthropic/"):
		return "anthropic"
	case strings.HasPrefix(model, "gpt-"), oSeries.MatchString(model), strings.HasPrefix(model, "openai/"):
		return "openai"
	}
	return "other"
}

// DisplayPath shows where a credential came from without the user's home path.
func DisplayPath(host types.HostEnv, file string) string {
	if rel, err := filepath.Rel(host.Home, file); err == nil && host.Home != "" && !strings.HasPrefix(rel, "..") {
		return "~/" + filepath.ToSlash(rel)
	}
	return file
}

func mustJSON(v any) string {
	data, _ := json.MarshalIndent(v, "", "  ")
	return string(data) + "\n"
}

func sortedEnvKeys(env map[string]string) []string {
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	slicesSort(keys)
	return keys
}

var claudeVersion = regexp.MustCompile(`-(\d+)-(\d+)$`)

// OpenRouterClaude is OpenRouter's ID for a Claude model: claude-sonnet-5-5 → anthropic/claude-sonnet-5.5.
func OpenRouterClaude(model string) string {
	return "anthropic/" + claudeVersion.ReplaceAllString(model, "-$1.$2")
}

// claudeKeyFallback is shell that switches a Claude model to OpenRouter when only OPENROUTER_API_KEY is set.
func claudeKeyFallback(assign string) string {
	return `if [ -z "${ANTHROPIC_API_KEY:-}" ] && [ -n "${OPENROUTER_API_KEY:-}" ]; then ` + assign + `; fi`
}
