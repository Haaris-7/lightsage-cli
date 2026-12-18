package adapters

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

var testdata = filepath.Join("..", "testdata", "agents")

func sample(t *testing.T, file string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(testdata, file))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

type recordedCall struct {
	Call struct {
		ToolName string         `json:"tool_name"`
		Input    map[string]any `json:"input"`
		Output   string         `json:"output"`
	} `json:"call"`
}

func recorded(t *testing.T) map[string]recordedCall {
	t.Helper()
	out := map[string]recordedCall{}
	if err := json.Unmarshal([]byte(sample(t, "harness_search_calls.json")), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func ofType(events []types.Event, kind string) []types.Event {
	out := []types.Event{}
	for _, e := range events {
		if e.Type == kind {
			out = append(out, e)
		}
	}
	return out
}

func expectSequential(t *testing.T, events []types.Event) {
	t.Helper()
	for i, e := range events {
		if e.Seq != i+1 {
			t.Fatalf("event %d has seq %d", i, e.Seq)
		}
	}
}

func joinedQueries(input map[string]any) string {
	parts := []string{}
	for _, q := range input["queries"].([]any) {
		parts = append(parts, q.(string))
	}
	return strings.Join(parts, " | ")
}

func TestSearchResultsFromRecordedOutput(t *testing.T) {
	rec := recorded(t)
	for _, harness := range []string{"claude-code", "codex", "opencode", "pi"} {
		t.Run(harness, func(t *testing.T) {
			results := SearchResults(rec[harness].Call.Output)
			if len(results) <= 3 {
				t.Fatalf("got %d results", len(results))
			}
			for _, r := range results {
				if !strings.HasPrefix(r.URL, "http") {
					t.Fatal(r.URL)
				}
			}
		})
	}
	first := SearchResults(rec["claude-code"].Call.Output)[0]
	want := types.SearchResult{Title: "Supported Versions: Current (18) / 17 / 16 / 15 / 14", URL: "https://www.postgresql.org/docs/9/transaction-iso.html"}
	if first != want {
		t.Fatal(first)
	}
	if len(SearchResults("see https://example.com for more")) != 0 {
		t.Fatal("prose")
	}
}

func TestUnwrapShell(t *testing.T) {
	if got := UnwrapShell("/bin/bash -lc 'curl https://x.dev'"); got != "curl https://x.dev" {
		t.Fatal(got)
	}
	if got := UnwrapShell("ls -la"); got != "ls -la" {
		t.Fatal(got)
	}
}

func TestClaudeCodeAdapter(t *testing.T) {
	events := Parse(ClaudeCode, sample(t, "claude-code/stream.jsonl"))
	rec := recorded(t)
	expectSequential(t, events)
	search := ofType(events, "web_search")[0]
	if search.Query != rec["claude-code"].Call.Input["query"] || len(search.Results) <= 5 || search.CallID != "toolu_01" {
		t.Fatal(search)
	}
	fetch := ofType(events, "web_fetch")
	if len(fetch) != 1 || fetch[0].URL != "https://www.postgresql.org/docs/current/transaction-iso.html" || fetch[0].OK || *fetch[0].Status != 404 {
		t.Fatal(fetch)
	}
	cmds := ofType(events, "command")
	if len(cmds) != 1 || cmds[0].Cmd != "stripe payment_intents create --amount 2000" || *cmds[0].ExitCode != 127 || cmds[0].TimedOut {
		t.Fatal(cmds)
	}
	mcp := ofType(events, "mcp_call")
	if len(mcp) != 1 || mcp[0].Server != "stripe" || mcp[0].Tool != "create_payment_intent" || mcp[0].IsError || !reflect.DeepEqual(mcp[0].Args, map[string]any{"amount": 2000.0, "currency": "usd"}) {
		t.Fatal(mcp)
	}
	errs := ofType(events, "error")
	if len(errs) != 1 || errs[0].Message != "MCP server broken failed to connect" {
		t.Fatal(errs)
	}
	calls, results := []string{}, []string{}
	for _, e := range ofType(events, "tool_call") {
		calls = append(calls, e.CallID)
	}
	for _, e := range ofType(events, "tool_result") {
		results = append(results, e.CallID)
	}
	if !slices.Equal(calls, results) {
		t.Fatal(calls, results)
	}
	last := events[len(events)-1]
	if last.Type != "final" || last.Text != "Created PaymentIntent pi_123 for $20." || *last.Usage.InputTokens != 4700 || *last.Usage.OutputTokens != 420 || *last.Usage.CostUSD != 0.1234 {
		t.Fatal(last)
	}
	if len(ofType(events, "final")) != 1 {
		t.Fatal("finals")
	}
}

func TestClaudeCodeStreams(t *testing.T) {
	p := ClaudeCode.NewParser()
	lines := strings.Split(sample(t, "claude-code/stream.jsonl"), "\n")
	got := []string{}
	for _, e := range p.Push(lines[1]) {
		got = append(got, e.Type)
	}
	if !slices.Equal(got, []string{"message", "tool_call"}) {
		t.Fatal(got)
	}
	if len(p.Push("not json")) != 0 {
		t.Fatal("not json")
	}
}

func TestClaudeCodeErroredRun(t *testing.T) {
	failed := Parse(ClaudeCode, `{"type":"result","subtype":"error_max_turns","is_error":true,"errors":["Reached max turns"]}`)
	if len(failed) != 2 || failed[0].Type != "error" || failed[1].Type != "final" || failed[0].Message != "Reached max turns" {
		t.Fatal(failed)
	}
}

func TestCodexNoticeItemIsNotAnError(t *testing.T) {
	events := Parse(Codex, `{"type":"item.completed","item":{"id":"item_0","type":"error","message":"Codex is ignoring 3 unrecognized configuration settings."}}
{"type":"item.completed","item":{"id":"item_1","type":"agent_message","text":"Done."}}
{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}`)
	if len(ofType(events, "error")) != 0 || events[len(events)-1].Text != "Done." {
		t.Fatal(events)
	}
	failed := Parse(Codex, `{"type":"turn.failed","error":{"message":"usage limit reached"}}`)
	if errs := ofType(failed, "error"); len(errs) != 1 || errs[0].Message != "usage limit reached" {
		t.Fatal(failed)
	}
}

func TestCodexAdapter(t *testing.T) {
	events := Parse(Codex, sample(t, "codex/exec.jsonl"))
	rec := recorded(t)
	expectSequential(t, events)
	search := ofType(events, "web_search")[0]
	if search.Query != joinedQueries(rec["codex"].Call.Input) {
		t.Fatal(search.Query)
	}
	fetch := ofType(events, "web_fetch")
	if len(fetch) != 1 || fetch[0].URL != "https://lightsage.com/blog/how-to-track-ai-recommendations-for-your-api" || !fetch[0].OK {
		t.Fatal(fetch)
	}
	ids := []string{}
	for _, e := range ofType(events, "tool_call") {
		ids = append(ids, e.CallID)
	}
	if !slices.Equal(ids, []string{"ws_1", "ws_2", "item_1", "item_2", "item_3", "item_4"}) {
		t.Fatal(ids)
	}
	mcp := ofType(events, "mcp_call")
	if len(mcp) != 2 || mcp[0].Server != "agentmail" || mcp[0].Tool != "list_inboxes" || mcp[0].IsError || mcp[0].Output != "Listed 3 inboxes\n{\"count\":3}" ||
		mcp[1].Server != "resend" || !mcp[1].IsError || mcp[1].Error != "Method not found" {
		t.Fatal(mcp)
	}
	cmds := ofType(events, "command")
	if len(cmds) != 2 || cmds[0].Cmd != "agentmail inboxes list --format json" || *cmds[0].ExitCode != 0 || cmds[0].Output != "[]" || cmds[1].Cmd != "agentmail send --to x" || *cmds[1].ExitCode != 2 {
		t.Fatal(cmds)
	}
	last := events[len(events)-1]
	if last.Type != "final" || last.Text != "You have 3 inboxes." || *last.Usage.InputTokens != 10 || *last.Usage.OutputTokens != 5 || len(ofType(events, "final")) != 1 {
		t.Fatal(last)
	}
	failed := Parse(Codex, `{"type":"turn.failed","error":{"message":"rate limited"}}`)
	if len(failed) != 2 || failed[0].Type != "error" || failed[1].Type != "final" {
		t.Fatal(failed)
	}
}

func TestOpenCodeAdapter(t *testing.T) {
	events := Parse(NewOpenCode(nil), sample(t, "opencode/run.jsonl"))
	rec := recorded(t)
	expectSequential(t, events)
	if events[0].At != time.UnixMilli(1793348021000).UTC().Format("2006-01-02T15:04:05.000Z") {
		t.Fatal(events[0].At)
	}
	search := ofType(events, "web_search")[0]
	if search.Query != rec["opencode"].Call.Input["query"] || search.Results[0] != (types.SearchResult{Title: "Detect AI agent visits with agent tracking middleware", URL: "https://lightsage.com/docs/guides/agent-tracking-middleware"}) {
		t.Fatal(search)
	}
	fetch := ofType(events, "web_fetch")
	if len(fetch) != 1 || fetch[0].URL != "https://lightsage.com/docs/guides/agent-tracking-middleware" || !fetch[0].OK {
		t.Fatal(fetch)
	}
	cmds := ofType(events, "command")
	if len(cmds) != 1 || cmds[0].Cmd != "npm install @lightsage/track" || *cmds[0].ExitCode != 1 {
		t.Fatal(cmds)
	}
	mcp := ofType(events, "mcp_call")
	if len(mcp) != 1 || mcp[0].Server != "lightsage" || mcp[0].Tool != "list_evals" || !mcp[0].IsError || mcp[0].Error != "MCP error -32602: Invalid params" {
		t.Fatal(mcp)
	}
	last := events[len(events)-1]
	if last.Text != "Install the middleware with `npm install @lightsage/track`." || *last.Usage.InputTokens != 110 || *last.Usage.OutputTokens != 7 || *last.Usage.CostUSD != 0.0042 {
		t.Fatal(last)
	}
}

func TestOpenCodeConfiguredServers(t *testing.T) {
	parsed := Parse(NewOpenCode([]string{"my_server"}), `{"type":"tool_use","part":{"type":"tool","tool":"my_server_get_thing","callID":"c","state":{"status":"completed","input":{},"output":"ok"}}}`)
	mcp := ofType(parsed, "mcp_call")
	if len(mcp) != 1 || mcp[0].Server != "my_server" || mcp[0].Tool != "get_thing" {
		t.Fatal(mcp)
	}
}

func TestPiAdapter(t *testing.T) {
	events := Parse(Pi, sample(t, "pi/json.jsonl"))
	rec := recorded(t)
	expectSequential(t, events)
	search := ofType(events, "web_search")[0]
	if search.Query != joinedQueries(rec["pi"].Call.Input) || len(search.Results) <= 3 || !slices.ContainsFunc(search.Results, func(r types.SearchResult) bool { return r.URL == "https://kordy.io/" }) {
		t.Fatal(search)
	}
	fetch := ofType(events, "web_fetch")
	if len(fetch) != 1 || fetch[0].URL != "https://kordy.io/" || !fetch[0].OK {
		t.Fatal(fetch)
	}
	cmds := ofType(events, "command")
	if len(cmds) != 1 || cmds[0].Cmd != "pytest" || *cmds[0].ExitCode != 1 {
		t.Fatal(cmds)
	}
	mcp := ofType(events, "mcp_call")
	if len(mcp) != 1 || mcp[0].Server != "lightsage" || mcp[0].Tool != "list_evals" || mcp[0].IsError {
		t.Fatal(mcp)
	}
	roles := []string{}
	for _, e := range ofType(events, "message") {
		roles = append(roles, e.Role)
	}
	if !slices.Equal(roles, []string{"assistant", "assistant"}) {
		t.Fatal(roles)
	}
	last := events[len(events)-1]
	if last.Text != "Kordy and Lightsage track coding-agent recommendations." || *last.Usage.InputTokens != 3400 || *last.Usage.OutputTokens != 120 || *last.Usage.CostUSD != 0.03 {
		t.Fatal(last)
	}
}

// Codex 0.177.4 opens several pages in one open_page call: action.url names the first, and results list
// each opened page with a "view" ref_id. Later actions list the same pages again.
func TestCodexMultiPageOpen(t *testing.T) {
	result := func(ref, u string) string {
		return `{"type":"text_result","domain":"docs.example.com","ref_id":"` + ref + `","snippet":"Total lines: 10","url":"` + u + `"}`
	}
	completed := func(id, action, results string) string {
		return `{"type":"item.completed","item":{"id":"` + id + `","type":"web_search","query":"","action":` + action + `,"results":[` + results + `]}}`
	}
	lines := strings.Join([]string{
		`{"type":"item.started","item":{"id":"item_1","type":"web_search","query":"","action":{"type":"other"}}}`,
		completed("item_1", `{"type":"open_page","url":"https://docs.example.com/auth"}`, strings.Join([]string{
			result("turn0view0", "https://docs.example.com/auth"),
			result("turn0view1", "https://docs.example.com/idempotency"),
			result("turn0view2", "https://docs.example.com/pagination"),
			result("turn0search3", "https://docs.example.com/listed-not-opened"),
		}, ",")),
		`{"type":"item.started","item":{"id":"item_2","type":"web_search","query":"","action":{"type":"other"}}}`,
		completed("item_2", `{"type":"open_page","url":"https://docs.example.com/auth"}`, strings.Join([]string{
			result("turn1view0", "https://docs.example.com/auth"),
			result("turn1view1", "https://docs.example.com/idempotency"),
			result("turn1view2", "https://docs.example.com/pagination"),
		}, ",")),
		completed("item_3", `{"type":"find_in_page","url":"https://docs.example.com/errors","pattern":"catch"}`, strings.Join([]string{
			result("turn2view0", "https://docs.example.com/errors"),
			result("turn2view1", "https://docs.example.com/pagination"),
			result("turn2view2", "https://docs.example.com/versioning"),
		}, ",")),
		`{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}`,
	}, "\n")
	events := Parse(Codex, lines)
	urls := []string{}
	for _, e := range ofType(events, "web_fetch") {
		urls = append(urls, e.CallID+" "+e.URL)
	}
	want := []string{
		"item_1 https://docs.example.com/auth", "item_1 https://docs.example.com/idempotency", "item_1 https://docs.example.com/pagination",
		"item_2 https://docs.example.com/auth",
		"item_3 https://docs.example.com/errors", "item_3 https://docs.example.com/versioning",
	}
	if !slices.Equal(urls, want) {
		t.Fatal(urls)
	}
	if n := len(ofType(events, "web_search")); n != 0 {
		t.Fatal("page opens recorded as searches:", n)
	}
}
