package hosted

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

const key = "ls_cli_secret_key"

var session = types.Session{
	ID: "20261214T101500Z-ab12", Command: "check", StartedAt: "2026-12-14T10:15:00.000Z", EndedAt: "2026-12-14T10:25:00.000Z",
	Agents: []types.AgentID{"claude-code:claude-sonnet-5-5"}, ConfigHash: "abc", RunIDs: []string{"discovery.p.claude-code_claude-sonnet-5-5.0"},
}

var scorecard = types.Scorecard{
	SessionID: session.ID, CreatedAt: session.StartedAt, Agents: session.Agents,
	Scores:   map[types.RunKind]types.ScoreCount{types.Discovery: {Misses: 1, Total: 1}, types.Preference: {}, types.Experience: {}},
	Items:    []types.ItemScore{{Kind: types.Discovery, ItemID: "p", Misses: 1, Total: 1, Name: "Best payments API?", AgentsMissed: []types.AgentID{"claude-code:claude-sonnet-5-5"}}},
	Findings: []types.Finding{{RuleID: "not-mentioned", Score: types.Discovery, Severity: "warning", Message: strings.Repeat("x", 5000), Runs: []types.RunRef{{RunID: "discovery.p.claude-code_claude-sonnet-5-5.0"}}}},
}

func runResult(id string) types.RunResult {
	return types.RunResult{
		Run:    types.Run{ID: id, Kind: types.Discovery, ItemID: "p", Agent: "claude-code:claude-sonnet-5-5", Prompt: "Best payments API?"},
		Status: types.StatusCompleted, TranscriptPath: "results/" + id + "/transcript.jsonl",
		RuleVerdicts:  []types.RuleVerdict{{RuleID: "mentioned", Message: "Not mentioned", Seqs: []int{2}}},
		JudgeVerdicts: []types.JudgeVerdict{{Criterion: "Names Stripe", Reason: "unclear", Seqs: []int{}}},
		Miss:          true, Findings: []types.Finding{}, DurationMs: 1235,
	}
}

func events(text string) []types.Event { return []types.Event{{Seq: 1, Type: "final", Text: text}} }

var brand = types.Brand{Name: "Stripe", Domain: "stripe.com", Aliases: []string{}}

func TestBuildUpload(t *testing.T) {
	upload, _ := BuildUpload(Input{Session: session, Scorecard: scorecard, Results: []types.RunResult{runResult(session.RunIDs[0])}, Brand: brand, Version: "1.2.3"})
	if upload.SessionID != session.ID || upload.CLIVersion != "1.2.3" || *upload.FinishedAt != session.EndedAt || upload.Brand != (UploadBrand{"Stripe", "stripe.com"}) {
		t.Fatalf("%#v", upload)
	}
	if upload.Scorecard.Items[0].ItemID != "p" || !reflect.DeepEqual(upload.Scorecard.Items[0].AgentsMissed, []types.AgentID{"claude-code:claude-sonnet-5-5"}) {
		t.Fatalf("%#v", upload.Scorecard.Items)
	}
	if n := utf8.RuneCountInString(upload.Scorecard.Findings[0].Message); n != 4000 {
		t.Fatal(n)
	}
	r := upload.Results[0]
	if r.RunID != session.RunIDs[0] || r.DurationMs != 1235 || r.RuleVerdicts[0].RuleID != "mentioned" || r.RuleVerdicts[0].Passed || r.JudgeVerdicts[0].Passed != nil || r.Preference != nil || r.Transcript != nil {
		t.Fatalf("%#v", r)
	}
	data, _ := json.Marshal(r)
	if strings.Contains(string(data), `"transcript"`) || !strings.Contains(string(data), `"preference":null`) {
		t.Fatal(string(data))
	}

	transcripts := map[string][]types.Event{"a": events("small"), "b": events(strings.Repeat("x", MaxTranscriptBytes))}
	upload, skipped := BuildUpload(Input{Session: session, Scorecard: scorecard, Results: []types.RunResult{runResult("a"), runResult("b")}, Brand: brand, Version: "1", Transcripts: transcripts})
	if !reflect.DeepEqual(skipped, []string{"b"}) || !reflect.DeepEqual(upload.Results[0].Transcript, events("small")) || upload.Results[1].Transcript != nil {
		t.Fatalf("%v %#v", skipped, upload.Results)
	}
}

func TestBuildUploadDescribesRuns(t *testing.T) {
	cfg := &types.Config{
		Brand:       brand,
		Competitors: []types.Competitor{{Name: "Adyen", Domain: "adyen.com", Aliases: []string{"Adyen N.V."}}},
		Prompts:     []types.DiscoveryPrompt{{ID: "p", Text: "Best payments API?", Topic: "Payments", Branded: true}},
		Preference:  []types.PreferenceEval{{ID: "vs-adyen", Prompt: "Stripe or Adyen?", Competitor: "adyen"}},
		Evals: []types.CustomEval{
			{ID: "cli", Kind: types.KindCLI, CLI: &types.CLIInputs{Install: "brew install stripe/stripe-cli/stripe", Bin: "stripe"}},
			{ID: "mcp", Kind: types.KindMCP, MCP: &types.MCPInputs{Name: "stripe", URL: "https://user:pw@mcp.stripe.com/v1?token=abc#x", Command: "npx -y @stripe/mcp --api-key=sk_test_secret_value_1", TokenEnv: "STRIPE_TOKEN", Env: []string{"STRIPE_KEY"}}},
			{ID: "sdk", Kind: types.KindSDK, SDK: &types.SDKInputs{Ecosystem: "npm", Package: "stripe"}},
			{ID: "plain", Kind: types.KindCustom},
		},
	}
	run := func(id string, kind types.RunKind, item string) types.RunResult {
		r := runResult(id)
		r.Run.Kind, r.Run.ItemID = kind, item
		return r
	}
	results := []types.RunResult{
		run("d", types.Discovery, "p"), run("d2", types.Discovery, "p"), run("pref", types.Preference, "vs-adyen"),
		run("cli", types.Experience, "cli"), run("mcp", types.Experience, "mcp"), run("sdk", types.Experience, "sdk"), run("plain", types.Experience, "plain"),
	}
	secret := "sk_test_secret_value_1"
	answers := map[string]string{"d": "Use Stripe with " + secret, "pref": strings.Repeat("é", MaxAnswer+10)}
	upload, _ := BuildUpload(Input{Session: session, Scorecard: scorecard, Results: results, Brand: brand, Version: "1", Config: cfg, Answers: answers, Secrets: []string{secret}})
	got := map[string]UploadResult{}
	for _, r := range upload.Results {
		got[r.RunID] = r
	}
	if d := got["d"]; *d.Answer != "Use Stripe with ***" || *d.Topic != "Payments" || !*d.Branded || d.Competitor != nil || d.Surface != nil {
		t.Fatalf("%#v", d)
	}
	if d2 := got["d2"]; d2.Answer == nil || *d2.Answer != "" {
		t.Fatalf("an answer must be sent even when empty: %#v", d2)
	}
	pref := got["pref"]
	if n := utf8.RuneCountInString(*pref.Answer); n != MaxAnswer {
		t.Fatal(n)
	}
	if !reflect.DeepEqual(pref.Competitor, &UploadCompetitor{Name: "Adyen", Domain: ptr("adyen.com"), Aliases: []string{"Adyen N.V."}}) {
		t.Fatalf("%#v", pref.Competitor)
	}
	if c := got["cli"]; c.Answer != nil || *c.Surface.Binary != "stripe" || c.Surface.URL != nil {
		t.Fatalf("%#v", c)
	}
	m := got["mcp"].Surface
	if *m.URL != "https://mcp.stripe.com/v1" || *m.Command != "npx -y @stripe/mcp --api-key=***" {
		t.Fatalf("%#v", m)
	}
	if s := got["sdk"].Surface; *s.Ecosystem != "npm" || *s.Package != "stripe" {
		t.Fatalf("%#v", s)
	}
	if got["plain"].Surface != nil {
		t.Fatalf("%#v", got["plain"])
	}
	data, _ := json.Marshal(upload)
	for _, leak := range []string{secret, "token=abc", "pw@", "STRIPE_TOKEN", "STRIPE_KEY"} {
		if strings.Contains(string(data), leak) {
			t.Errorf("upload holds %q", leak)
		}
	}
}

func TestUploadPrintsTheNotFoundMessageAsIs(t *testing.T) {
	message := "`stripe.dev` is not one of your brands in Lightsage, so the upload was not saved. Set `brand.domain` in lightsage.yaml to `stripe.com`, your brand's domain in Lightsage, then upload again."
	body, _ := json.Marshal(map[string]string{"detail": message})
	_, _, err := UploadLocalRun(context.Background(), Upload{SessionID: "s"}, Deps{APIKey: key, HTTP: respond(404, string(body))})
	var he *Error
	if !errors.As(err, &he) || err.Error() != message || !he.Config {
		t.Fatalf("%v", err)
	}
}

func TestAPIURL(t *testing.T) {
	cases := []struct{ in, want, err string }{
		{"", "https://api.lightsage.com", ""},
		{"https://staging.example.com/public-api/", "https://staging.example.com/public-api", ""},
		{"http://127.0.0.1:8001", "http://127.0.0.1:8001", ""},
		{"http://example.com", "", "must use https"},
		{"nope", "", "isn't a URL"},
	}
	for _, c := range cases {
		got, err := APIURL(c.in)
		if got != c.want || (c.err == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.err)) {
			t.Errorf("%q: %q %v", c.in, got, err)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func respond(status int, body string) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		if r.Header.Get("X-Lightsage-Api-Key") != key {
			return nil, errors.New("no key")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{}}, nil
	})}
}

func TestUploadErrors(t *testing.T) {
	ctx := context.Background()
	upload := Upload{SessionID: "s"}
	failures := []struct {
		client *http.Client
		want   string
	}{
		{respond(401, "{}"), "didn't accept your API key"},
		{respond(403, "{}"), "give it write access"},
		{respond(413, `{"detail":"Transcripts are over 16 MB in all."}`), "(413): Transcripts are over 16 MB in all."},
		{respond(422, `{"detail":[{"loc":["body","agents"],"msg":"List should have at least 1 item"}]}`), "(422): agents: List should have at least 1 item"},
		{&http.Client{Transport: roundTrip(func(*http.Request) (*http.Response, error) { return nil, errors.New("dial " + key + ": ENOTFOUND") })}, "Couldn't reach Lightsage at https://api.lightsage.com"},
	}
	for _, f := range failures {
		_, _, err := UploadLocalRun(ctx, upload, Deps{APIKey: key, HTTP: f.client})
		if err == nil || !strings.Contains(err.Error(), f.want) || strings.Contains(err.Error(), key) {
			t.Errorf("%v", err)
		}
	}
	if _, _, err := UploadLocalRun(ctx, upload, Deps{HTTP: respond(201, "{}")}); err == nil || !strings.Contains(err.Error(), "lightsage auth login") {
		t.Fatal(err)
	}
	reply := `{"id":"r","session_id":"s","has_transcripts":false}`
	if _, created, _ := UploadLocalRun(ctx, upload, Deps{APIKey: key, HTTP: respond(201, reply)}); !created {
		t.Fatal("201 not created")
	}
	if run, created, _ := UploadLocalRun(ctx, upload, Deps{APIKey: key, HTTP: respond(200, reply)}); created || run.ID != "r" {
		t.Fatal("200 created")
	}
}

func ptr(s string) *string { return &s }
