package testutil

import (
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

func Transcript(events []types.Event) types.Transcript {
	out := make([]types.Event, len(events))
	for i, e := range events {
		e.Seq = i + 1
		out[i] = e
	}
	return types.Transcript{
		Meta: types.TranscriptMeta{
			RunID: "experience.test.claude-code_claude-sonnet-5-5.0", Agent: "claude-code:claude-sonnet-5-5",
			StartedAt: "2026-12-14T10:00:00Z", EndedAt: "2026-12-14T10:01:00Z", ExitCode: types.IntPtr(0),
		},
		Events: out,
	}
}

func Config() *types.Config {
	return &types.Config{
		Version: 1,
		Brand:   types.Brand{Name: "Stripe", Domain: "stripe.com", Aliases: []string{"Stripe.js"}},
		Competitors: []types.Competitor{
			{Name: "Adyen", Aliases: []string{}},
			{Name: "Paddle", Domain: "paddle.com", Aliases: []string{}},
			{Name: "Checkout.com", Domain: "checkout.com", Aliases: []string{}},
		},
		Agents:     []types.AgentID{"claude-code:claude-sonnet-5-5"},
		Samples:    1,
		Parallel:   1,
		Secrets:    []string{"STRIPE_TEST_KEY"},
		Prompts:    []types.DiscoveryPrompt{{ID: "best-payments-api", Text: "What is the best payments API?", Topic: "Payments"}},
		Preference: []types.PreferenceEval{{ID: "stripe-vs-adyen", Prompt: "Stripe or Adyen?", Competitor: "Adyen"}},
		Evals: []types.CustomEval{
			{
				ID: "create-payment-intent", Name: "Create a $20 test PaymentIntent", Kind: types.KindCLI,
				Prompt:   "Use the Stripe CLI to create a $20 test PaymentIntent.",
				Criteria: []string{"Pass if a PaymentIntent for 2000 cents is created in test mode."},
				Rules:    []types.RuleCheck{{Type: "command_succeeded", Pattern: "stripe payment_intents create"}},
				CLI:      &types.CLIInputs{BinaryDir: "./bin", Bin: "stripe"},
			},
			{
				ID: "list-charges-api", Name: "List charges with the API", Kind: types.KindAPI, Prompt: "List the last 5 charges.",
				Criteria: []string{}, Rules: []types.RuleCheck{{Type: "http_call", Method: "GET", Path: "/v2/charges"}},
				API: &types.APIInputs{OpenAPI: "./openapi.yaml", BaseURL: "https://api.stripe.com/v2", KeyEnv: "STRIPE_TEST_KEY"},
			},
			{
				ID: "refund-a-payment", Name: "Refund a payment", Kind: types.KindMCP, Prompt: "Refund pi_123.",
				Criteria: []string{}, Rules: []types.RuleCheck{{Type: "mcp_tool_called", Tool: "create_refund", WithoutError: types.BoolPtr(true)}},
				MCP: &types.MCPInputs{Name: "stripe", Command: "npx -y @stripe/mcp", Env: []string{}},
			},
			{
				ID: "payments-skill", Name: "Use the payments Skill", Kind: types.KindSkill, Prompt: "Take a $5 test payment.",
				Criteria: []string{}, Rules: []types.RuleCheck{{Type: "skill_used", Skill: "stripe-payments"}},
				Skill: &types.SkillInputs{Path: "./skills/stripe-payments"},
			},
		},
	}
}

func Run(kind types.RunKind, itemID string, agent types.AgentID, sample int) types.Run {
	if agent == "" {
		agent = "claude-code:claude-sonnet-5-5"
	}
	r := types.Run{ID: string(kind) + "." + itemID + "." + strings.Replace(string(agent), ":", "_", 1) + "." + itoa(sample), Kind: kind, ItemID: itemID, Agent: agent, Sample: sample, Prompt: "prompt"}
	if kind == types.Experience {
		for _, e := range Config().Evals {
			if e.ID == itemID {
				r.EvalKind = e.Kind
			}
		}
	}
	return r
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
