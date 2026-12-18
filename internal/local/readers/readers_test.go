package readers

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/config"
)

var testdata, _ = filepath.Abs("../testdata")

func commandNames(text string, skip ...string) []string {
	out := []string{}
	for _, c := range ParseHelp(text, skip...).Commands {
		out = append(out, c.Name)
	}
	return out
}

func flags(page HelpPage) []HelpFlag {
	out := []HelpFlag{}
	for _, f := range page.Flags {
		out = append(out, *f)
	}
	return out
}

func TestParseHelp(t *testing.T) {
	page := ParseHelp(`Manage your Acme account.

Usage:
  acme [command]

Available Commands:
  auth        Log in and out
  deploy      Deploy an app
  api-performance Run performance evals

Flags:
      --api-key string   API key
  -h, --help             help for acme

Global Flags:
      --debug   Print debug output
`)
	if page.Description != "Manage your Acme account." || page.Usage != "acme [command]" {
		t.Fatalf("%#v", page)
	}
	cmds := []HelpCommand{}
	for _, c := range page.Commands {
		cmds = append(cmds, *c)
	}
	if !reflect.DeepEqual(cmds, []HelpCommand{
		{"auth", "Log in and out", "Available Commands"},
		{"deploy", "Deploy an app", "Available Commands"},
		{"api-performance", "Run performance evals", "Available Commands"},
	}) {
		t.Fatalf("%#v", cmds)
	}
	if !reflect.DeepEqual(flags(page), []HelpFlag{
		{CLIFlag{Name: "--api-key", Arg: "string", Description: "API key"}, false},
		{CLIFlag{Name: "--debug", Description: "Print debug output"}, true},
	}) {
		t.Fatalf("%#v", flags(page))
	}

	click := ParseHelp(`Usage: acme [OPTIONS] COMMAND [ARGS]...

  Acme command line.

Options:
  --name TEXT  The name to use
  --help       Show this message and exit.

Commands:
  init    Initialize a project
  deploy  Deploy the project
`)
	if click.Usage != "acme [OPTIONS] COMMAND [ARGS]..." || click.Description != "Acme command line." {
		t.Fatalf("%#v", click)
	}
	if got := commandNames(`Usage: acme [OPTIONS] COMMAND [ARGS]...

Commands:
  init    Initialize a project
  deploy  Deploy the project
`); !reflect.DeepEqual(got, []string{"init", "deploy"}) {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(flags(click), []HelpFlag{{CLIFlag{Name: "--name", Arg: "TEXT", Description: "The name to use"}, false}}) {
		t.Fatalf("%#v", flags(click))
	}

	clap := ParseHelp(`A fast tool

Usage: acme [OPTIONS] <COMMAND>

Commands:
  build  Compile the project
  run    Run a binary
  help   Print this message or the help of the given subcommand(s)

Options:
  -c, --config <FILE>
          Config file to use
  -V, --version
          Print version
`)
	if got := commandNames(`Commands:
  build  Compile the project
  run    Run a binary
  help   Print this message or the help of the given subcommand(s)
`); !reflect.DeepEqual(got, []string{"build", "run", "help"}) {
		t.Fatal(got)
	}
	if !reflect.DeepEqual(flags(clap), []HelpFlag{{CLIFlag{Name: "--config", Short: "-c", Arg: "<FILE>", Description: "Config file to use"}, false}}) {
		t.Fatalf("%#v", flags(clap))
	}

	cases := []struct {
		text string
		skip []string
		want []string
	}{
		{`Usage: acme [options] [command]

Options:
  -V, --version             output the version number

Commands:
  create [options] <name>   Create a project
  ls|list                   List projects
  help [command]            display help for command
`, nil, []string{"create", "list", "help"}},
		{`Manage apps

USAGE
  $ acme apps:COMMAND

TOPICS
  apps:config  manage app config

COMMANDS
  apps:create   create a new app
  apps:destroy  permanently destroy an app
`, nil, []string{"apps:config", "apps:create", "apps:destroy"}},
		{`Examples:
  acme deploy --prod

Commands:
  acme serve [port]  Start the server
  this line is prose without columns
`, []string{"acme"}, []string{"serve"}},
		{"\x1b[1mCommands:\x1b[0m\n  \x1b[32mbuild\x1b[0m  Build it\n", nil, []string{"build"}},
	}
	for _, c := range cases {
		if got := commandNames(c.text, c.skip...); !reflect.DeepEqual(got, c.want) {
			t.Errorf("got %q want %q", got, c.want)
		}
	}
	if u := ParseHelp("Manage apps\n\nUSAGE\n  $ acme apps:COMMAND\n").Usage; u != "acme apps:COMMAND" {
		t.Fatal(u)
	}

	argparse := ParseHelp(`usage: acme [-h] {create,list} ...

Acme tool.

positional arguments:
  {create,list}
    create       Create a thing
    list         List things

options:
  -h, --help     show this help message and exit
  -o FILE, --output FILE
                 Where to write
`)
	cmds = nil
	for _, c := range argparse.Commands {
		cmds = append(cmds, *c)
	}
	if !reflect.DeepEqual(cmds, []HelpCommand{{"create", "Create a thing", "positional arguments"}, {"list", "List things", "positional arguments"}}) {
		t.Fatalf("%#v", cmds)
	}
	if !reflect.DeepEqual(flags(argparse), []HelpFlag{{CLIFlag{Name: "--output", Short: "-o", Arg: "FILE", Description: "Where to write"}, false}}) {
		t.Fatalf("%#v", flags(argparse))
	}
}

func TestCrawlCobra(t *testing.T) {
	bin := filepath.Join(testdata, "readers/fake-cobra")
	r, err := CrawlCLI(context.Background(), []string{bin}, "", HostExec(HostExecOptions{}), CrawlOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r.HelpForm != HelpLong || r.Name != "paylane" || r.Description != "The official command-line tool to interact with Paylane." {
		t.Fatalf("%#v", r)
	}
	if len(r.GlobalFlags) != 1 || r.GlobalFlags[0].Name != "--api-key" {
		t.Fatalf("%#v", r.GlobalFlags)
	}
	paths := []string{}
	var create, update CLICommandInfo
	for _, c := range r.Commands {
		p := strings.Join(c.Path, " ")
		paths = append(paths, p)
		if p == "customers create" {
			create = c
		}
		if p == "update" {
			update = c
		}
	}
	if !reflect.DeepEqual(paths, []string{"customers", "customers create", "customers list", "customers retrieve", "listen", "login", "update"}) {
		t.Fatal(paths)
	}
	want := CLICommandInfo{Path: []string{"customers", "create"}, Description: "Create a customer", Usage: "paylane customers create [flags]", Flags: []CLIFlag{
		{Name: "--data", Short: "-d", Arg: "stringArray", Description: "Data for the API request"},
		{Name: "--email", Arg: "string", Description: "The customer's email address, used for receipts"},
		{Name: "--name", Arg: "string", Description: "The customer's full name"},
	}}
	if !reflect.DeepEqual(create, want) {
		t.Fatalf("%#v", create)
	}
	if !update.NotCrawled || r.Truncated {
		t.Fatalf("%#v %v", update, r.Truncated)
	}
}

func TestCrawlLimits(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	exec := func(_ context.Context, argv []string) ExecResult {
		mu.Lock()
		calls++
		mu.Unlock()
		rows := []string{}
		for _, n := range []string{"alpha", "beta", "gamma"} {
			rows = append(rows, fmt.Sprintf("  %s  Does %s things at depth %d", n, n, len(argv)-2))
		}
		return ExecResult{Stdout: "Usage:\n  deep [command]\n\nCommands:\n" + strings.Join(rows, "\n") + "\n"}
	}
	r, err := CrawlCLI(context.Background(), []string{"deep"}, "", exec, CrawlOptions{MaxDepth: 2, MaxCommands: 5})
	if err != nil {
		t.Fatal(err)
	}
	crawled := 0
	for _, c := range r.Commands {
		if !c.NotCrawled {
			crawled++
		}
	}
	if calls != 6 || !r.Truncated || crawled != 5 {
		t.Fatal(calls, r.Truncated, crawled)
	}

	tiny := func(_ context.Context, argv []string) ExecResult {
		if argv[len(argv)-1] == "-h" {
			return ExecResult{Stderr: "Usage of tiny:\n  -name string\n    \tthe name to greet (default world)\n", Code: 2}
		}
		return ExecResult{Stderr: "flag provided but not defined: -help", Code: 2}
	}
	if r, _ := CrawlCLI(context.Background(), []string{"tiny"}, "", tiny, CrawlOptions{}); r.HelpForm != HelpShort {
		t.Fatal(r.HelpForm)
	}
	nothing := func(context.Context, []string) ExecResult { return ExecResult{Code: 1} }
	if _, err := CrawlCLI(context.Background(), []string{"nothing"}, "", nothing, CrawlOptions{}); err == nil || !strings.Contains(err.Error(), "printed no help") {
		t.Fatal(err)
	}
}

func TestSplitCommand(t *testing.T) {
	got, err := SplitCommand(`npx -y "@acme/mcp server" --x='a b' c\ d ""`)
	if err != nil || !reflect.DeepEqual(got, []string{"npx", "-y", "@acme/mcp server", "--x=a b", "c d", ""}) {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := SplitCommand(`echo "open`); err == nil || !strings.Contains(err.Error(), "Unclosed") {
		t.Fatal(err)
	}
}

func TestHostExecKillsGroup(t *testing.T) {
	started := time.Now()
	r := HostExec(HostExecOptions{Timeout: 500 * time.Millisecond})(context.Background(), []string{"sh", "-c", "sleep 30 & echo $!; wait"})
	if time.Since(started) > 5*time.Second {
		t.Fatal("didn't time out")
	}
	pid := strings.TrimSpace(r.Stdout)
	if pid == "" || r.Code != -1 {
		t.Fatalf("%#v", r)
	}
	time.Sleep(100 * time.Millisecond)
	if _, err := os.Stat("/proc/" + pid); err == nil {
		if data, _ := os.ReadFile("/proc/" + pid + "/stat"); !strings.Contains(string(data), ") Z") {
			t.Fatalf("grandchild %s still alive", pid)
		}
	}

	started = time.Now()
	r = HostExec(HostExecOptions{Timeout: 10 * time.Second})(context.Background(), []string{"sh", "-c", "sleep 30 & echo $!"})
	if r.Code != 0 || time.Since(started) > 5*time.Second {
		t.Fatalf("%#v %v", r, time.Since(started))
	}
}

func TestLoadOpenAPI(t *testing.T) {
	spec, err := LoadOpenAPI(context.Background(), "openapi.yaml", LoadOpenAPIOptions{Dir: testdata})
	if err != nil {
		t.Fatal(err)
	}
	if spec.Title != "Stripe test" || spec.Version != "1" || spec.SpecVersion != "3.0.0" || !reflect.DeepEqual(spec.Servers, []string{"https://api.stripe.com"}) {
		t.Fatalf("%#v", spec)
	}
	if !reflect.DeepEqual(spec.AuthSchemes, []OpenAPIAuthScheme{{Name: "basicAuth", Type: "http", Scheme: "basic"}, {Name: "bearerAuth", Type: "http", Scheme: "bearer"}}) {
		t.Fatalf("%#v", spec.AuthSchemes)
	}
	both := []string{"basicAuth", "bearerAuth"}
	want := []OpenAPIOperation{
		{Method: "GET", Path: "/v1/charges", OperationID: "GetCharges", Summary: "List all charges", Tags: []string{"Charges"}, Auth: both},
		{Method: "POST", Path: "/v1/charges", OperationID: "PostCharges", Summary: "Create a charge.", Tags: []string{}, Auth: both, Deprecated: true},
		{Method: "POST", Path: "/v1/payment_intents", OperationID: "PostPaymentIntents", Summary: "Create a PaymentIntent", Tags: []string{}, Auth: both},
		{Method: "GET", Path: "/v1/status", Summary: "API status", Tags: []string{}, Auth: []string{}},
	}
	if !reflect.DeepEqual(spec.Operations, want) {
		t.Fatalf("%#v", spec.Operations)
	}

	swagger := `{"swagger":"2.0","info":{"title":"Pets","version":"2.1"},"host":"api.pets.dev","basePath":"/v2","schemes":["https"],
"securityDefinitions":{"key":{"type":"apiKey","in":"header","name":"X-Api-Key"}},"security":[{"key":[]}],
"paths":{"/pets":{"get":{"operationId":"listPets","summary":"List pets"}}}}`
	var asked string
	spec, err = LoadOpenAPI(context.Background(), "https://pets.dev/swagger.json", LoadOpenAPIOptions{HTTP: serve(func(r *http.Request) (int, string, string) {
		asked = r.URL.String()
		return 200, "", swagger
	})})
	if err != nil || asked != "https://pets.dev/swagger.json" {
		t.Fatal(err, asked)
	}
	if !reflect.DeepEqual(spec.Servers, []string{"https://api.pets.dev/v2"}) || !reflect.DeepEqual(spec.AuthSchemes, []OpenAPIAuthScheme{{Name: "key", Type: "apiKey", In: "header", ParamName: "X-Api-Key"}}) {
		t.Fatalf("%#v", spec)
	}
	if op := spec.Operations[0]; op.Method != "GET" || op.Path != "/pets" || !reflect.DeepEqual(op.Auth, []string{"key"}) {
		t.Fatalf("%#v", op)
	}

	for _, c := range []struct {
		status     int
		body, want string
	}{
		{200, "<html></html>", "isn't JSON or YAML"},
		{404, "nope", "HTTP 404"},
		{200, `{"hello":"world"}`, "isn't an OpenAPI"},
	} {
		_, err := LoadOpenAPI(context.Background(), "https://x.dev/a", LoadOpenAPIOptions{HTTP: serve(func(*http.Request) (int, string, string) { return c.status, "", c.body })})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v", err)
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func serve(handle func(*http.Request) (status int, contentType, body string)) *http.Client {
	return &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
		status, ct, body := handle(r)
		h := http.Header{}
		if ct != "" {
			h.Set("Content-Type", ct)
		}
		return &http.Response{StatusCode: status, Header: h, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	})}
}

var mcpEnv = map[string]string{"PATH": os.Getenv("PATH"), "HOME": "/tmp", "PAYLANE_KEY": "pk_test_secret_value", "SECRET_FROM_HOST": "x"}

func getenv(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestStdioMCP(t *testing.T) {
	ctx := context.Background()
	argv := mcpServerArgv("ok")
	r, err := ListStdioMCPTools(ctx, argv, "", StdioMCPOptions{Getenv: getenv(mcpEnv), EnvNames: []string{"PAYLANE_KEY"}})
	if err != nil {
		t.Fatal(err)
	}
	want := MCPReadout{
		Source: strings.Join(argv, " "), Transport: "stdio", ServerName: "paylane-mcp", ServerVersion: "1.2.0",
		Instructions: "Key set: yes; home leaked: no",
		Tools: []MCPToolInfo{
			{Name: "create_refund", Description: "Refund a payment", Params: []string{"payment", "amount"}, Required: []string{"payment"}},
			{Name: "list_customers", Description: "List customers", Params: []string{"limit"}, Required: []string{}},
		},
	}
	if !reflect.DeepEqual(r, want) {
		t.Fatalf("%#v", r)
	}
	if _, err := ListStdioMCPTools(ctx, mcpServerArgv("hang"), "", StdioMCPOptions{Getenv: getenv(mcpEnv), Timeout: 300 * time.Millisecond}); err == nil || !strings.Contains(err.Error(), "within 0s") {
		t.Fatal(err)
	}
	_, err = ListStdioMCPTools(ctx, mcpServerArgv("crash"), "", StdioMCPOptions{Getenv: getenv(mcpEnv), EnvNames: []string{"PAYLANE_KEY"}})
	if err == nil || !strings.Contains(err.Error(), "boom with ***") || strings.Contains(err.Error(), "pk_test_secret_value") {
		t.Fatal(err)
	}
}

func rpcResult(body string) string {
	switch {
	case strings.Contains(body, `"initialize"`):
		return `{"jsonrpc":"2.0","id":1,"result":{"serverInfo":{"name":"remote","version":"3"}}}`
	case strings.Contains(body, `"tools/list"`):
		return `{"jsonrpc":"2.0","id":2,"result":{"tools":[{"name":"search","inputSchema":{"properties":{"q":{}}}}]}}`
	}
	return ""
}

func TestRemoteMCP(t *testing.T) {
	ctx := context.Background()
	var seen []http.Header
	sse := serve(func(r *http.Request) (int, string, string) {
		seen = append(seen, r.Header.Clone())
		body, _ := io.ReadAll(r.Body)
		result := rpcResult(string(body))
		if result == "" {
			return 202, "", ""
		}
		return 200, "text/event-stream", "event: message\ndata: " + result + "\n\n"
	})
	sse.Transport = withSession(sse.Transport)
	r, err := ListRemoteMCPTools(ctx, "https://mcp.paylane.dev/mcp", RemoteMCPOptions{TokenEnv: "PAYLANE_KEY", Getenv: getenv(mcpEnv), HTTP: sse})
	if err != nil {
		t.Fatal(err)
	}
	if r.Transport != "http" || r.ServerName != "remote" || r.Tools[0].Name != "search" || !reflect.DeepEqual(r.Tools[0].Params, []string{"q"}) {
		t.Fatalf("%#v", r)
	}
	if seen[0].Get("Authorization") != "Bearer pk_test_secret_value" || seen[0].Get("Mcp-Session-Id") != "" || seen[len(seen)-1].Get("Mcp-Session-Id") != "s-1" {
		t.Fatalf("%v", seen)
	}

	plain := serve(func(r *http.Request) (int, string, string) {
		body, _ := io.ReadAll(r.Body)
		if result := rpcResult(string(body)); result != "" {
			return 200, "application/json", result
		}
		return 202, "", ""
	})
	if r, err := ListRemoteMCPTools(ctx, "https://mcp.paylane.dev/mcp", RemoteMCPOptions{HTTP: plain}); err != nil || len(r.Tools) != 1 {
		t.Fatal(err)
	}

	denied := serve(func(*http.Request) (int, string, string) { return 401, "", "bad token pk_test_secret_value" })
	_, err = ListRemoteMCPTools(ctx, "https://mcp.paylane.dev/mcp", RemoteMCPOptions{TokenEnv: "PAYLANE_KEY", Getenv: getenv(mcpEnv), HTTP: denied})
	if err == nil || !strings.Contains(err.Error(), "Check the token in PAYLANE_KEY") || strings.Contains(err.Error(), "pk_test_secret_value") {
		t.Fatal(err)
	}
	if _, err := ListRemoteMCPTools(ctx, "https://x.dev", RemoteMCPOptions{TokenEnv: "MISSING_KEY", Getenv: getenv(mcpEnv), HTTP: denied}); err == nil || !strings.Contains(err.Error(), "MISSING_KEY isn't set") {
		t.Fatal(err)
	}
}

func withSession(next http.RoundTripper) http.RoundTripper {
	return roundTrip(func(r *http.Request) (*http.Response, error) {
		resp, err := next.RoundTrip(r)
		if resp != nil {
			resp.Header.Set("Mcp-Session-Id", "s-1")
		}
		return resp, err
	})
}

func TestReadDocsURL(t *testing.T) {
	ctx := context.Background()
	client := serve(func(r *http.Request) (int, string, string) {
		if r.URL.String() == "https://docs.paylane.dev/llms.txt" {
			return 200, "", "# Paylane\n\n- [Quickstart](https://docs.paylane.dev/quickstart.md): start\n- [API](https://docs.paylane.dev/api.md)\n"
		}
		return 404, "", ""
	})
	if got := ReadDocsURL(ctx, "https://docs.paylane.dev", client, 0); !reflect.DeepEqual(got, []DocsPage{
		{Location: "https://docs.paylane.dev/quickstart.md", Title: "Quickstart"},
		{Location: "https://docs.paylane.dev/api.md", Title: "API"},
	}) {
		t.Fatalf("%#v", got)
	}
	calls := 0
	html := serve(func(*http.Request) (int, string, string) { calls++; return 200, "text/html", "<html></html>" })
	if got := ReadDocsURL(ctx, "https://paylane.dev/docs", html, 0); !reflect.DeepEqual(got, []DocsPage{{Location: "https://paylane.dev/docs", Title: "https://paylane.dev/docs"}}) || calls != 2 {
		t.Fatalf("%#v %d", got, calls)
	}
}

func TestReadProduct(t *testing.T) {
	cobra := filepath.Join(testdata, "readers/fake-cobra")
	server := strings.Join(mcpServerArgv("ok"), " ")
	summary := ReadProduct(context.Background(), ProductInputs{
		Domain:  "paylane.dev",
		CLI:     []string{cobra, "definitely-not-a-real-cli-xyz"},
		OpenAPI: []string{"openapi.yaml"},
		MCP:     []MCPTarget{MCPTargetOf(server)},
		Skills:  []string{"skills"},
		Docs:    &DocsInputs{Files: []string{"skills/stripe-payments/SKILL.md"}},
	}, ReadProductOptions{Dir: testdata, Getenv: getenv(map[string]string{"PATH": os.Getenv("PATH")})})
	if summary.Domain != "paylane.dev" || len(summary.CLI) != 1 || len(summary.CLI[0].Commands) != 7 || len(summary.OpenAPI[0].Operations) != 4 {
		t.Fatalf("%#v", summary)
	}
	if len(summary.MCP) != 1 || summary.MCP[0].Tools[0].Name != "create_refund" || summary.MCP[0].Tools[1].Name != "list_customers" {
		t.Fatalf("%#v %#v", summary.MCP, summary.Errors)
	}
	if !reflect.DeepEqual(summary.Skills, []SkillInfo{{Path: "skills/stripe-payments", Name: "stripe-payments", Description: "Create and refund Stripe test payments."}}) {
		t.Fatalf("%#v", summary.Skills)
	}
	if !reflect.DeepEqual(summary.Docs, []DocsPage{{Location: "skills/stripe-payments/SKILL.md", Title: "SKILL.md"}}) {
		t.Fatalf("%#v", summary.Docs)
	}
	if len(summary.Errors) != 1 || summary.Errors[0].Reader != "cli" || summary.Errors[0].Source != "definitely-not-a-real-cli-xyz" {
		t.Fatalf("%#v", summary.Errors)
	}
}

func TestInputsFromConfig(t *testing.T) {
	loaded, err := config.Load(filepath.Join(testdata, "lightsage.yaml"), false)
	if err != nil {
		t.Fatal(err)
	}
	in := InputsFromConfig(loaded.Config, testdata, false)
	want := ProductInputs{
		Domain: "stripe.com", Brand: "Stripe",
		CLI:     []string{filepath.Join(testdata, "bin/stripe")},
		OpenAPI: []string{filepath.Join(testdata, "openapi.yaml")},
		MCP:     []MCPTarget{{Command: "npx -y @stripe/mcp --tools=all", Env: []string{"STRIPE_TEST_KEY"}}},
		Skills:  []string{filepath.Join(testdata, "skills/stripe-payments")},
	}
	if !reflect.DeepEqual(in, want) {
		t.Fatalf("%#v", in)
	}
}
