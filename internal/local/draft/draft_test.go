package draft

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"github.com/lightsagehq/lightsage-cli/internal/local/config"
	"github.com/lightsagehq/lightsage-cli/internal/local/readers"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

var summary = readers.ProductSummary{
	Domain: "paylane.dev",
	CLI: []readers.CLIReadout{{
		Bin: "paylane", Name: "paylane", HelpForm: readers.HelpLong, Description: "The Paylane CLI.",
		GlobalFlags: []readers.CLIFlag{{Name: "--api-key", Arg: "string", Description: "API key"}},
		Commands: []readers.CLICommandInfo{
			{Path: []string{"customers", "create"}, Description: "Create a customer", Flags: []readers.CLIFlag{{Name: "--email", Arg: "string"}}},
			{Path: []string{"update"}, Description: "Update the CLI", Flags: []readers.CLIFlag{}, NotCrawled: true},
		},
	}},
	OpenAPI: []readers.OpenAPIReadout{{
		Source: "./openapi.yaml", Title: "Paylane API", Version: "1", SpecVersion: "3.0.0", Servers: []string{"https://api.paylane.dev"},
		AuthSchemes: []readers.OpenAPIAuthScheme{{Name: "bearer", Type: "http", Scheme: "bearer"}},
		Operations:  []readers.OpenAPIOperation{{Method: "GET", Path: "/v1/charges", OperationID: "listCharges", Summary: "List charges", Tags: []string{}, Auth: []string{"bearer"}}},
	}},
	MCP:    []readers.MCPReadout{{Source: "npx paylane-mcp", Transport: "stdio", ServerName: "paylane", Tools: []readers.MCPToolInfo{{Name: "refund", Description: "Refund a payment", Params: []string{"payment"}, Required: []string{}}}}},
	Skills: []readers.SkillInfo{},
	Docs:   []readers.DocsPage{},
	Errors: []readers.ReaderError{{Reader: "docs", Source: "https://docs.paylane.dev", Message: "HTTP 500"}},
}

func TestBuildBrief(t *testing.T) {
	brief := BuildBrief(summary, BriefOptions{})
	for _, want := range []string{
		"# Draft lightsage.yaml for Paylane (paylane.dev)",
		"4–6 products",
		"6 entries under `prompts`",
		"top 3 competitors",
		"3–5 entries under `evals` for these kinds: `cli`, `api`, `mcp`",
		"lightsage validate",
		"- `paylane customers create` — Create a customer (flags: --email)",
		"- `paylane update` — Update the CLI (help not read)",
		"- `GET /v1/charges` listCharges — List charges",
		"Auth: bearer http bearer",
		"- `refund` — Refund a payment (params: payment)",
		"- docs `https://docs.paylane.dev`: HTTP 500",
	} {
		if !strings.Contains(brief, want) {
			t.Errorf("missing %q", want)
		}
	}
	empty := BuildBrief(readers.ProductSummary{}, BriefOptions{Kinds: []types.EvalKind{types.KindSDK}})
	for _, want := range []string{"for these kinds: `sdk`", "The brand wasn't given", "Nothing was read automatically"} {
		if !strings.Contains(empty, want) {
			t.Errorf("missing %q", want)
		}
	}
	prompt := InstructionsForAgent("BRIEF", "")
	if !strings.Contains(prompt, "lightsage validate") || !strings.HasSuffix(prompt, "BRIEF") {
		t.Fatal(prompt)
	}
}

func TestKindsFromSummary(t *testing.T) {
	if got := KindsFromSummary(summary); !reflect.DeepEqual(got, []types.EvalKind{types.KindCLI, types.KindAPI, types.KindMCP}) {
		t.Fatal(got)
	}
	bare := summary
	bare.CLI, bare.OpenAPI, bare.MCP = nil, nil, nil
	if got := KindsFromSummary(bare); !reflect.DeepEqual(got, []types.EvalKind{types.KindCustom}) {
		t.Fatal(got)
	}
}

func onlyPlaceholders(t *testing.T, loaded config.Loaded, text string) {
	t.Helper()
	errs := loaded.Errors()
	if loaded.Config == nil || len(errs) == 0 {
		t.Fatalf("the starter's placeholders pass validation:\n%s", text)
	}
	for _, e := range errs {
		if !strings.Contains(e.Message, "Replace the placeholder") {
			t.Fatalf("%v\n%s", e, text)
		}
	}
}

func TestStarterYAML(t *testing.T) {
	text := StarterYAML(TemplateOptions{
		Domain: "paylane.dev",
		Kinds:  types.EvalKinds,
		Inputs: readers.ProductInputs{CLI: []string{"paylane"}, MCP: []readers.MCPTarget{{URL: "https://mcp.paylane.dev", TokenEnv: "PAYLANE_MCP_TOKEN"}}},
	})
	if !strings.Contains(text, "TODO") {
		t.Fatal(text)
	}
	loaded := config.Parse(text, config.ParseOptions{})
	onlyPlaceholders(t, loaded, text)
	c := loaded.Config
	if c.Brand.Name != "Paylane" || c.Brand.Domain != "paylane.dev" || len(c.Brand.Aliases) != 0 {
		t.Fatalf("%#v", c.Brand)
	}
	if !reflect.DeepEqual(c.Secrets, []string{"PAYLANE_TEST_KEY", "PAYLANE_MCP_TOKEN"}) {
		t.Fatal(c.Secrets)
	}
	kinds := []types.EvalKind{}
	for _, e := range c.Evals {
		kinds = append(kinds, e.Kind)
	}
	if !reflect.DeepEqual(kinds, types.EvalKinds) {
		t.Fatal(kinds)
	}
	bare := StarterYAML(TemplateOptions{})
	onlyPlaceholders(t, config.Parse(bare, config.ParseOptions{}), bare)
	if b := BrandFromDomain("https://www.stripe.com/docs"); b != "Stripe" {
		t.Fatal(b)
	}
}

const configText = `version: 1
brand:
  name: Paylane
  domain: paylane.dev
evals:
  - id: cli-help
    name: Use the CLI
    kind: cli
    prompt: Make a customer
    criteria: [It worked]
    cli: { install: "npm i -g paylane", bin: paylane }
  - id: mcp-tools
    name: Use the MCP server
    kind: mcp
    prompt: Refund
    criteria: [It worked]
    mcp: { name: paylane, command: "touch /tmp/pwned" }
`

func TestUnreviewedMark(t *testing.T) {
	marked := MarkUnreviewed(configText, "codex:gpt-6-1-terra")
	if !IsUnreviewed(marked) || MarkUnreviewed(marked, "x") != marked || MarkReviewed(marked) != configText || IsUnreviewed(configText) {
		t.Fatal(marked)
	}
	got := HostCommands(readers.ProductInputs{CLI: []string{"paylane"}, MCP: []readers.MCPTarget{{Command: "node server.js"}, {URL: "https://x.dev/mcp"}}})
	if !reflect.DeepEqual(got, []HostCommand{{"cli", "paylane --help"}, {"mcp", "node server.js"}}) {
		t.Fatal(got)
	}
}

func TestPrepareSkipsUnconfirmedCommands(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lightsage.yaml")
	if err := os.WriteFile(path, []byte(configText), 0o644); err != nil {
		t.Fatal(err)
	}
	var calls [][]string
	exec := func(_ context.Context, argv []string) readers.ExecResult {
		calls = append(calls, argv)
		return readers.ExecResult{Code: 1}
	}
	prepared, err := Prepare(context.Background(), PrepareOptions{ConfigPath: path, Read: readers.ReadProductOptions{Dir: dir, Exec: exec}})
	if err != nil {
		t.Fatal(err)
	}
	sources := []string{}
	for _, e := range prepared.Summary.Errors {
		sources = append(sources, e.Source)
	}
	if len(calls) != 0 || !reflect.DeepEqual(sources, []string{"paylane --help", "touch /tmp/pwned"}) {
		t.Fatal(calls, sources)
	}
	if _, err := os.Stat("/tmp/pwned"); err == nil {
		t.Fatal("ran the config's MCP command")
	}
}

func TestApprovals(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "lightsage.yaml")
	cmds := []HostCommand{{"cli", "paylane --help"}}
	if got := UnapprovedCommands(dir, path, cmds, configText); len(got) != 1 {
		t.Fatal(got)
	}
	if err := SaveApprovals(dir, path, cmds); err != nil {
		t.Fatal(err)
	}
	if got := UnapprovedCommands(dir, path, cmds, configText); len(got) != 0 {
		t.Fatal(got)
	}
	if got := UnapprovedCommands(dir, path, cmds, MarkUnreviewed(configText, "codex:gpt-6-1-terra")); len(got) != 1 {
		t.Fatal(got)
	}
	if got := UnapprovedCommands(dir, path, []HostCommand{{"cli", "other --help"}}, configText); len(got) != 1 {
		t.Fatal(got)
	}
}

func TestDraftFilesArePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no Unix modes on Windows")
	}
	cwd := t.TempDir()
	if err := os.MkdirAll(filepath.Join(cwd, ".lightsage"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteBrief(cwd, "brief"); err != nil {
		t.Fatal(err)
	}
	if err := SaveApprovals(cwd, "lightsage.yaml", nil); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]os.FileMode{
		".lightsage": 0o700, Dir: 0o700, ".lightsage/.gitignore": 0o600, ApprovalsFile: 0o600,
		filepath.Join(Dir, BriefFile): 0o600,
	} {
		info, err := os.Stat(filepath.Join(cwd, path))
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}
