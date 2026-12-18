package run

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/lightsagehq/lightsage-cli/internal/local/store"
	"github.com/lightsagehq/lightsage-cli/internal/local/testutil"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

func TestRunSession(t *testing.T) {
	cfg := testutil.Config()
	cfg.Evals = cfg.Evals[:1]
	cfg.Evals[0].Criteria = nil
	d := testutil.ReplayDriver(func(prompt string) string {
		if strings.Contains(prompt, "PaymentIntent") {
			return testutil.ClaudeStream([]testutil.Step{{Bash: "stripe payment_intents create --amount 2000", Output: "pi_1"}}, "Created pi_1.")
		}
		return testutil.ClaudeStream(nil, "Use Stripe. It is the best payments API, ahead of Adyen.")
	})
	agent := SelectedAgent{ID: claude, Model: "claude-sonnet-5-5", Driver: d, Credentials: testutil.FakeCredentials()}
	r := &testutil.FakeRunner{}
	st := store.New(t.TempDir())
	runs := ExpandRuns(cfg, ExpandOptions{Agents: []types.AgentID{claude}, Samples: 1})
	out, err := RunSession(context.Background(), SessionOptions{
		Command: "check", Config: cfg, ConfigText: "version: 1", ConfigDir: testdata, Runs: runs, Agents: []SelectedAgent{agent},
		Runner: r, Image: "img", Store: st, Parallel: 2, Env: map[string]string{"STRIPE_TEST_KEY": "sk_test_1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Results) != 3 || out.Interrupted {
		t.Fatalf("results=%d interrupted=%v", len(out.Results), out.Interrupted)
	}
	if out.Session.ConfigHash != ConfigHash("version: 1") || out.Session.EndedAt == "" || len(out.Session.RunIDs) != 3 || out.Session.JudgeAgent != "" {
		t.Errorf("session = %+v", out.Session)
	}
	if out.Scorecard.Scores[types.Discovery].Total != 1 || out.Scorecard.Scores[types.Experience].Misses != 0 {
		t.Errorf("scores = %+v", out.Scorecard.Scores)
	}
	for _, b := range r.Boxes {
		if b.Closed != 1 {
			t.Errorf("box %s closed %d times", b.ID(), b.Closed)
		}
	}
	saved, err := st.ReadScorecard(out.Session.ID)
	if err != nil || saved == nil || saved.SessionID != out.Session.ID {
		t.Errorf("saved = %+v, %v", saved, err)
	}

	cfg.Prompts[0].Text = "changed"
	w, _ := st.OpenSession(out.Session.ID)
	for _, res := range out.Results {
		res.DurationMs = 90_000
		if err := w.WriteResult(res); err != nil {
			t.Fatal(err)
		}
	}
	var progress strings.Builder
	card, results, err := RejudgeSession(context.Background(), RejudgeOptions{Config: cfg, Store: st, SessionID: out.Session.ID, Progress: StreamProgress(&progress, false)})
	if strings.Contains(progress.String(), "1m30s") || !strings.Contains(progress.String(), "(0s)") || results[0].DurationMs != 90_000 {
		t.Errorf("progress should show the judging time and keep the run's: %q", progress.String())
	}
	if err != nil || len(results) != 3 || card.SessionID != out.Session.ID {
		t.Errorf("rejudge = %+v, %v", card, err)
	}
	if _, _, err := RejudgeSession(context.Background(), RejudgeOptions{Config: cfg, Store: st, SessionID: out.Session.ID, RunID: "nope"}); err == nil {
		t.Error("rejudged a missing run")
	}
}

func TestSessionRecordsItsJudgeAndRejudgeSeesTheSavedDiff(t *testing.T) {
	cfg := testutil.Config()
	cfg.Evals = cfg.Evals[:1]
	cfg.Prompts, cfg.Preference = nil, nil
	d := testutil.ReplayDriver(func(prompt string) string {
		if strings.HasPrefix(prompt, "Judge one run") {
			return testutil.ClaudeStream(nil, `{"verdicts":[{"criterion":1,"pass":false,"reason":"No file.","seqs":[1]},{"criterion":2,"pass":false,"reason":"No file.","seqs":[1]}]}`)
		}
		return testutil.ClaudeStream(nil, "I couldn't do it.")
	})
	agent := SelectedAgent{ID: claude, Model: "claude-sonnet-5-5", Driver: d, Credentials: testutil.FakeCredentials()}
	st := store.New(t.TempDir())
	runs := ExpandRuns(cfg, ExpandOptions{Agents: []types.AgentID{claude}, Samples: 1})
	out, err := RunSession(context.Background(), SessionOptions{
		Command: "check", Config: cfg, ConfigText: "version: 1", ConfigDir: testdata, Runs: runs, Agents: []SelectedAgent{agent}, JudgeAgent: &agent,
		Runner: &testutil.FakeRunner{}, Image: "img", Store: st, Parallel: 1, Env: map[string]string{"STRIPE_TEST_KEY": "sk_test_1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	saved, err := st.ReadSession(out.Session.ID)
	if err != nil || saved.JudgeAgent != claude {
		t.Fatalf("session = %+v, %v", saved, err)
	}
	j := &recordingJudge{}
	if _, _, err := RejudgeSession(context.Background(), RejudgeOptions{Config: cfg, Store: st, SessionID: out.Session.ID, Judge: j}); err != nil {
		t.Fatal(err)
	}
	if len(j.prompts) != 1 || !strings.Contains(j.prompts[0], "Changes to the workspace: none.") || !strings.Contains(j.prompts[0], "at the end of the run: none.") {
		t.Errorf("rejudge prompts = %q", j.prompts)
	}
}

func TestDraftWithAgent(t *testing.T) {
	d := testutil.ReplayDriver(func(string) string { return testutil.ClaudeStream(nil, "Done.") })
	r := &testutil.FakeRunner{Handler: func(cmd string, box *testutil.FakeBox) (types.RunOutput, bool) {
		if strings.HasPrefix(cmd, "cat") {
			box.SetFile("/workspace/lightsage.yaml", "version: 1\n")
		}
		return types.RunOutput{}, false
	}}
	agent := SelectedAgent{ID: claude, Model: "claude-sonnet-5-5", Driver: d, Credentials: testutil.FakeCredentials()}
	text, err := DraftWithAgent(context.Background(), AgentDraftOptions{Runner: r, Image: "img", Agent: agent, Brief: "brief"})
	if err != nil || text != "version: 1\n" {
		t.Errorf("text=%q err=%v", text, err)
	}
	empty := &testutil.FakeRunner{}
	if _, err := DraftWithAgent(context.Background(), AgentDraftOptions{Runner: empty, Image: "img", Agent: agent, Brief: "brief"}); err == nil || !strings.Contains(err.Error(), "didn't write lightsage.yaml") {
		t.Errorf("err = %v", err)
	}
}

func TestMain(m *testing.M) {
	os.Setenv("LIGHTSAGE_NO_KEYCHAIN", "1")
	os.Exit(m.Run())
}
