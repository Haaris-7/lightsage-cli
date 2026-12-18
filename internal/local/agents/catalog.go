package agents

import (
	"regexp"
	"slices"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

var Harnesses = []types.Harness{types.ClaudeCode, types.Codex, types.OpenCode, types.Pi}

var DefaultModel = map[types.Harness]string{
	types.ClaudeCode: "claude-sonnet-5-5",
	types.Codex:      "gpt-6-1-terra",
	types.OpenCode:   "gpt-6-1-terra",
	types.Pi:         "claude-sonnet-5-5",
}

var claudeModels = []string{
	"claude-sonnet-5-5", "claude-sonnet-5", "claude-opus-5-5", "claude-opus-5", "claude-fable-5-2", "claude-fable-5-1",
	"claude-fable-5", "claude-opus-4-8", "claude-opus-4-7", "claude-opus-4-6", "claude-sonnet-4-6", "claude-sonnet-4-5",
	"claude-haiku-5-5", "claude-haiku-4-5",
}

var gptModels = []string{
	"gpt-6-2-astra", "gpt-6-2-sol", "gpt-6-1-terra", "gpt-6-1-sol", "gpt-6-astra", "gpt-6-sol", "gpt-6-luna",
	"gpt-5-6-terra", "gpt-5-6-sol", "gpt-5-6-luna", "gpt-5-5", "gpt-5-4", "gpt-5-4-mini",
}

var KnownModels = map[types.Harness][]string{
	types.ClaudeCode: claudeModels,
	types.Codex:      gptModels,
	types.OpenCode:   append(append([]string{}, gptModels...), claudeModels...),
	types.Pi:         append(append([]string{}, claudeModels...), gptModels...),
}

var agentIDPattern = regexp.MustCompile(`^([a-z-]+):([a-z0-9][a-z0-9./-]*)$`)

func IsHarness(v string) bool { return slices.Contains(Harnesses, types.Harness(v)) }

// OptionalHarnesses never block doctor or check: they often need an extra API key, so a missing or
// expired login skips them instead.
var OptionalHarnesses = []types.Harness{types.OpenCode, types.Pi}

func IsOptional(h types.Harness) bool { return slices.Contains(OptionalHarnesses, h) }

// ParseID parses `<harness>:<model>`; OpenCode and Pi also take `provider/model`.
func ParseID(v string) (types.AgentRef, bool) {
	m := agentIDPattern.FindStringSubmatch(v)
	if m == nil || !IsHarness(m[1]) {
		return types.AgentRef{}, false
	}
	h := types.Harness(m[1])
	if (h == types.ClaudeCode || h == types.Codex) && strings.Contains(m[2], "/") {
		return types.AgentRef{}, false
	}
	return types.AgentRef{ID: types.AgentID(v), Harness: h, Model: m[2]}, true
}

func IsKnown(ref types.AgentRef) bool { return slices.Contains(KnownModels[ref.Harness], ref.Model) }

func ID(h types.Harness, model string) types.AgentID {
	if model == "" {
		model = DefaultModel[h]
	}
	return types.AgentID(string(h) + ":" + model)
}
