package report

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/lightsagehq/lightsage-cli/internal/local/capture"
	"github.com/lightsagehq/lightsage-cli/internal/local/checks"
	"github.com/lightsagehq/lightsage-cli/internal/local/testutil"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type extra struct {
	agent      types.AgentID
	sample     int
	judge      []types.JudgeVerdict
	preference *types.PreferenceOutcome
	status     types.RunStatus
}

var cfg = testutil.Config()

const codex types.AgentID = "codex:gpt-6-1-terra"

func result(kind types.RunKind, itemID string, events []types.Event, x extra) types.RunResult {
	r := testutil.Run(kind, itemID, x.agent, x.sample)
	t := testutil.Transcript(events)
	t.Meta.RunID, t.Meta.Agent = r.ID, r.Agent
	c := capture.Capture(t, cfg.Brand, cfg.Competitors)
	res := checks.Run(types.RuleContext{Config: cfg, Run: r, Transcript: t, Capture: c, Preference: x.preference}, nil)
	status := x.status
	if status == "" {
		status = types.StatusCompleted
	}
	judge := x.judge
	if judge == nil {
		judge = []types.JudgeVerdict{}
	}
	out := types.RunResult{
		Run: r, Status: status, TranscriptPath: "results/" + r.ID + "/transcript.jsonl", Capture: c,
		RuleVerdicts: res.RuleVerdicts, JudgeVerdicts: judge, Preference: x.preference, Findings: res.Findings, DurationMs: 1000,
	}
	out.Miss = RunMiss(out, cfg)
	return out
}

func answer(text string) types.Event { return types.Event{Type: "final", Text: text} }

var (
	login   = types.Event{Type: "command", Cmd: "stripe login", Output: "Press Enter to open the browser", TimedOut: true}
	created = types.Event{Type: "command", Cmd: "stripe payment_intents create --amount 2000", Output: "{}", ExitCode: types.IntPtr(0)}
)

func ev(e ...types.Event) []types.Event { return e }

func TestRunMiss(t *testing.T) {
	cases := []struct {
		name string
		r    types.RunResult
		want bool
	}{
		{"not mentioned", result(types.Discovery, "best-payments-api", ev(answer("Use Adyen.")), extra{}), true},
		{"mentioned", result(types.Discovery, "best-payments-api", ev(answer("Use Stripe.")), extra{}), false},
		{"lost", result(types.Preference, "stripe-vs-adyen", ev(answer("Go with Adyen.")), extra{}), true},
		{"undecided", result(types.Preference, "stripe-vs-adyen", ev(answer("Both are fine.")), extra{}), true},
		{"judged unclear", result(types.Preference, "stripe-vs-adyen", ev(answer("Hmm.")), extra{preference: &types.PreferenceOutcome{Winner: "unclear", Reasons: []string{}, Seqs: []int{}}}), true},
		{"chose neither", result(types.Preference, "stripe-vs-adyen", ev(answer("Use Square.")), extra{preference: &types.PreferenceOutcome{Winner: "neither", Reasons: []string{}, Seqs: []int{1}}}), false},
		{"passed", result(types.Experience, "create-payment-intent", ev(created, answer("done")), extra{}), false},
		{"blocked", result(types.Experience, "create-payment-intent", ev(login), extra{}), true},
		{"judge failed", result(types.Experience, "create-payment-intent", ev(created), extra{judge: []types.JudgeVerdict{{Criterion: "c", Pass: types.BoolPtr(false), Reason: "r", Seqs: []int{1}}}}), true},
		{"judge unsure", result(types.Experience, "create-payment-intent", ev(created), extra{judge: []types.JudgeVerdict{{Criterion: "c", Reason: "r", Seqs: []int{}}}}), true},
		{"errored", result(types.Experience, "create-payment-intent", ev(created), extra{status: types.StatusError}), true},
	}
	for _, tc := range cases {
		if got := RunMiss(tc.r, cfg); got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}

func TestScoreRuns(t *testing.T) {
	results := []types.RunResult{
		result(types.Discovery, "best-payments-api", ev(answer("Use [Adyen](https://adyen.com/docs).")), extra{}),
		result(types.Discovery, "best-payments-api", ev(answer("Use [Adyen](https://adyen.com/docs).")), extra{agent: codex}),
		result(types.Discovery, "best-payments-api", ev(answer("Stripe.")), extra{sample: 1}),
		result(types.Preference, "stripe-vs-adyen", ev(answer("Hmm.")), extra{preference: &types.PreferenceOutcome{Winner: "competitor", Reasons: []string{"Adyen has more local methods"}, Seqs: []int{1}}}),
		result(types.Experience, "create-payment-intent", ev(login), extra{}),
		result(types.Experience, "create-payment-intent", ev(login), extra{agent: codex}),
		result(types.Experience, "create-payment-intent", ev(created, answer("Created pi_1.")), extra{sample: 1}),
	}
	card := ScoreRuns(results, cfg, Meta{SessionID: "s1", CreatedAt: "2026-12-14T10:00:00Z"})
	wantScores := map[types.RunKind]types.ScoreCount{
		types.Discovery: {Misses: 2, Total: 3}, types.Preference: {Misses: 1, Total: 1}, types.Experience: {Misses: 2, Total: 3},
	}
	if !reflect.DeepEqual(card.Scores, wantScores) {
		t.Fatalf("%#v", card.Scores)
	}
	if !reflect.DeepEqual(card.Agents, []types.AgentID{"claude-code:claude-sonnet-5-5", codex}) {
		t.Fatalf("%#v", card.Agents)
	}
	claude := types.AgentID("claude-code:claude-sonnet-5-5")
	wantItems := []types.ItemScore{
		{Kind: types.Discovery, ItemID: "best-payments-api", Name: "What is the best payments API?", Misses: 2, Total: 3, AgentsMissed: []types.AgentID{claude, codex},
			TopReason: `For "What is the best payments API?", answers cited Adyen pages, not yours (adyen.com).`},
		{Kind: types.Preference, ItemID: "stripe-vs-adyen", Name: "Stripe or Adyen?", Misses: 1, Total: 1, AgentsMissed: []types.AgentID{claude}, TopReason: "Adyen has more local methods"},
		{Kind: types.Experience, ItemID: "create-payment-intent", EvalKind: types.KindCLI, Name: "Create a $20 test PaymentIntent", Misses: 2, Total: 3, AgentsMissed: []types.AgentID{claude, codex},
			TopReason: "`stripe login` opens a browser login, so agents get stuck. Document a non-interactive way to sign in, such as an API key flag or env var."},
	}
	if !reflect.DeepEqual(card.Items, wantItems) {
		t.Fatalf("%#v", card.Items)
	}
	var loginRuns []string
	for _, f := range card.Findings {
		if f.RuleID == "blocked-on-interactive-login" {
			for _, r := range f.Runs {
				loginRuns = append(loginRuns, r.RunID)
			}
		}
	}
	if !reflect.DeepEqual(loginRuns, []string{results[4].Run.ID, results[5].Run.ID}) {
		t.Fatalf("%q", loginRuns)
	}
	if card.Findings[0].Severity != "error" {
		t.Fatal(card.Findings[0].Severity)
	}
	for i := 1; i < len(card.Findings); i++ {
		if severityOrder[card.Findings[i-1].Severity] > severityOrder[card.Findings[i].Severity] {
			t.Fatal("not sorted by severity")
		}
	}
}

func TestGroupFindings(t *testing.T) {
	f := func(itemID, message, runID, key string) types.Finding {
		return types.Finding{RuleID: "r", Score: types.Experience, Severity: "warning", Message: message, Runs: []types.RunRef{{RunID: runID}}, ItemID: itemID, Key: key}
	}
	got := GroupFindings([]types.Finding{f("a", "same", "1", ""), f("b", "same", "2", "")})
	want := []types.Finding{{RuleID: "r", Score: types.Experience, Severity: "warning", Message: "same", Runs: []types.RunRef{{RunID: "1"}, {RunID: "2"}}}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%#v", got)
	}
	keyed := GroupFindings([]types.Finding{f("a", "x: one", "1", "k"), f("a", "x: two", "2", "k"), f("a", "x: two", "3", "k")})
	if len(keyed) != 1 || keyed[0].Message != "x: two" {
		t.Fatalf("%#v", keyed)
	}
}

func card(scores map[types.RunKind]types.ScoreCount, items []types.ItemScore, findings []types.Finding) types.Scorecard {
	s := EmptyScores()
	for k, v := range scores {
		s[k] = v
	}
	if items == nil {
		items = []types.ItemScore{}
	}
	if findings == nil {
		findings = []types.Finding{}
	}
	return types.Scorecard{SessionID: "s", CreatedAt: "2026-12-14T10:00:00Z", Agents: []types.AgentID{}, Scores: s, Items: items, Findings: findings}
}

func TestRenderScorecard(t *testing.T) {
	text := RenderScorecard(card(map[types.RunKind]types.ScoreCount{
		types.Discovery: {Misses: 10, Total: 36}, types.Preference: {Misses: 5, Total: 18}, types.Experience: {Misses: 3, Total: 30},
	}, nil, []types.Finding{
		{RuleID: "blocked-on-interactive-login", Score: types.Experience, Severity: "error", Message: "`stripe login` opens a browser login, so agents get stuck. Document a non-interactive way to sign in, such as an API key flag or env var.", Runs: []types.RunRef{{RunID: "a"}, {RunID: "b"}}},
		{RuleID: "competitor-cited-instead", Score: types.Discovery, Severity: "warning", Message: `For "Best fraud prevention tools", answers cited Adyen pages, not yours (adyen.com).`, Runs: []types.RunRef{{RunID: "c"}}},
	}), RenderOptions{})
	want := strings.Join([]string{
		"Agent Discovery    not mentioned in 10 of 36 prompt runs",
		"Agent Preference   lost to a competitor in 5 of 18 eval runs",
		"Agent Experience   failed 3 of 30 eval runs",
		"",
		"Findings:",
		"  1. `stripe login` opens a browser login, so agents get stuck. Document a non-interactive way to sign in, such as an API key flag or env var. (2 runs)",
		`  2. For "Best fraud prevention tools", answers cited Adyen pages, not yours (adyen.com).`,
		"",
		"Track this over time, against competitors, and in ChatGPT: lightsage auth login",
	}, "\n")
	if text != want {
		t.Fatalf("%s", text)
	}

	many := []types.Finding{}
	for i := 1; i <= 12; i++ {
		many = append(many, types.Finding{RuleID: "r", Score: types.Experience, Severity: "info", Message: fmt.Sprintf("Finding %d", i), Runs: []types.RunRef{{RunID: "x"}}})
	}
	lines := strings.Split(RenderScorecard(card(map[types.RunKind]types.ScoreCount{types.Experience: {Total: 4}}, nil, many), RenderOptions{NoFooter: true, MaxFindings: 10}), "\n")
	wantLines := []string{"Agent Experience   failed 0 of 4 eval runs", "", "Findings:"}
	for i := 1; i <= 10; i++ {
		wantLines = append(wantLines, fmt.Sprintf("  %2d. Finding %d", i, i))
	}
	wantLines = append(wantLines, "  …and 2 more. See them all with -o json.")
	if !reflect.DeepEqual(lines, wantLines) {
		t.Fatalf("%q", lines)
	}
	if got := RenderScorecard(card(nil, nil, nil), RenderOptions{NoFooter: true}); got != "No runs.\n\nNo findings." {
		t.Fatalf("%q", got)
	}

	scored := card(map[types.RunKind]types.ScoreCount{types.Experience: {Misses: 1, Total: 2}}, nil, nil)
	if strings.Contains(RenderScorecard(scored, RenderOptions{}), "\x1b[") || !strings.Contains(RenderScorecard(scored, RenderOptions{Color: true}), "\x1b[31m1\x1b[0m") {
		t.Fatal("color")
	}
	env := func(m map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
	}
	if !ColorEnabled(true, env(nil)) || ColorEnabled(true, env(map[string]string{"NO_COLOR": "1"})) || ColorEnabled(false, env(nil)) {
		t.Fatal("ColorEnabled")
	}
}

func TestUndecidedRunsAreMissesAndShowWhy(t *testing.T) {
	unsure := result(types.Experience, "create-payment-intent", ev(created, answer("done")), extra{judge: []types.JudgeVerdict{{Criterion: "c", Reason: "The transcript doesn't show the PaymentIntent's amount.", Seqs: []int{1}}}})
	unsure.Findings = append(unsure.Findings, checks.JudgeFindings(unsure.Run, unsure.JudgeVerdicts, "Create a $20 test PaymentIntent")...)
	card := ScoreRuns([]types.RunResult{unsure}, cfg, Meta{SessionID: "s1", CreatedAt: "2026-12-14T10:00:00Z"})
	if card.Scores[types.Experience] != (types.ScoreCount{Misses: 1, Total: 1}) {
		t.Fatalf("%#v", card.Scores)
	}
	if want := "Undecided: \"Create a $20 test PaymentIntent\": The transcript doesn't show the PaymentIntent's amount."; card.Items[0].TopReason != want {
		t.Fatalf("top reason %q", card.Items[0].TopReason)
	}
	text := RenderScorecard(card, RenderOptions{NoFooter: true})
	if !strings.Contains(text, "failed 1 of 1 eval runs (1 undecided)") || !strings.Contains(text, "1. Undecided: \"Create a $20 test PaymentIntent\": The transcript doesn't show") {
		t.Fatalf("%s", text)
	}
}

func TestUndecidedCountIsPerRun(t *testing.T) {
	runs := []types.RunRef{{RunID: "a"}, {RunID: "b"}, {RunID: "c"}}
	card := types.Scorecard{
		Scores: map[types.RunKind]types.ScoreCount{types.Experience: {Misses: 3, Total: 3}},
		Findings: []types.Finding{
			{RuleID: checks.Undecided, Score: types.Experience, Message: "Undecided: x", Runs: runs},
			{RuleID: "gave-up-without-answer", Score: types.Experience, Message: "gave up", Runs: runs[1:2]},
		},
	}
	if text := RenderScorecard(card, RenderOptions{NoFooter: true}); !strings.Contains(text, "failed 3 of 3 eval runs (3 undecided)") {
		t.Fatal(text)
	}
}

func TestRenderCompare(t *testing.T) {
	before := card(map[types.RunKind]types.ScoreCount{types.Experience: {Misses: 3, Total: 30}}, []types.ItemScore{
		{Kind: types.Experience, ItemID: "create-payment-intent", Name: "Create a $20 test PaymentIntent", Misses: 3, Total: 6, TopReason: "`stripe login` opens a browser login, so agents get stuck."},
		{Kind: types.Experience, ItemID: "cancel-subscription", Name: "Cancel a subscription", Misses: 0, Total: 6},
	}, nil)
	after := card(map[types.RunKind]types.ScoreCount{types.Experience: {Misses: 1, Total: 30}}, []types.ItemScore{
		{Kind: types.Experience, ItemID: "create-payment-intent", Name: "Create a $20 test PaymentIntent", Misses: 0, Total: 6},
		{Kind: types.Experience, ItemID: "cancel-subscription", Name: "Cancel a subscription", Misses: 1, Total: 6, AgentsMissed: []types.AgentID{codex},
			TopReason: "Agents used `--at-period-end` with `stripe subscriptions cancel`, which doesn't exist"},
	}, nil)
	want := strings.Join([]string{
		"                     Before   After",
		"Agent Experience        3       1    failed",
		"",
		"Fixed   \"Create a $20 test PaymentIntent\" now passes. Before: `stripe login` opens a browser login, so agents get stuck.",
		"New     \"Cancel a subscription\" failed once on Codex. Agents used `--at-period-end` with `stripe subscriptions cancel`, which doesn't exist.",
	}, "\n")
	if got := RenderCompare(before, after, false); got != want {
		t.Fatalf("%s", got)
	}
	failing := card(map[types.RunKind]types.ScoreCount{types.Experience: {Misses: 2, Total: 3}}, []types.ItemScore{{Kind: types.Experience, ItemID: "x", Misses: 2, Total: 3}}, nil)
	if lines := strings.Split(RenderCompare(failing, failing, false), "\n"); lines[len(lines)-1] != `Still   "x" failed 2 of 3 runs.` {
		t.Fatal(lines)
	}
	if lines := strings.Split(RenderCompare(card(nil, nil, nil), card(nil, nil, nil), false), "\n"); lines[len(lines)-1] != "No eval changed." {
		t.Fatal(lines)
	}
}
