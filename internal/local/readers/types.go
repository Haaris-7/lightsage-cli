package readers

import "context"

type ExecResult struct {
	Stdout string
	Stderr string
	// Code is -1 when the process was killed, e.g. on timeout.
	Code int
}

// Exec runs a command without a shell. It lets the `--help` crawl run on the host or inside a Box.
type Exec func(ctx context.Context, argv []string) ExecResult

type CLIFlag struct {
	// Name is e.g. `--api-key`, or `-v` when the flag has no long form.
	Name  string `json:"name"`
	Short string `json:"short,omitempty"`
	// Arg is the value placeholder, e.g. `string` or `<FILE>`.
	Arg         string `json:"arg,omitempty"`
	Description string `json:"description"`
}

type CLICommandInfo struct {
	// Path holds the words after the binary, e.g. `["customers", "create"]`.
	Path        []string  `json:"path"`
	Description string    `json:"description"`
	Usage       string    `json:"usage,omitempty"`
	Flags       []CLIFlag `json:"flags"`
	// NotCrawled is set for commands listed by their parent but not crawled (limits, or commands like `update` that may act on --help).
	NotCrawled bool `json:"notCrawled,omitempty"`
}

type HelpForm string

const (
	HelpLong   HelpForm = "--help"
	HelpShort  HelpForm = "-h"
	HelpPrefix HelpForm = "help-prefix"
	HelpSuffix HelpForm = "help-suffix"
)

type CLIReadout struct {
	// Bin is the command as given, e.g. `npx -y @acme/cli`.
	Bin string `json:"bin"`
	// Name is the program's own name, from its usage line, e.g. `acme`.
	Name        string           `json:"name"`
	HelpForm    HelpForm         `json:"helpForm"`
	Description string           `json:"description"`
	Usage       string           `json:"usage,omitempty"`
	GlobalFlags []CLIFlag        `json:"globalFlags"`
	Commands    []CLICommandInfo `json:"commands"`
	// Truncated is true when the depth or command limit stopped the crawl.
	Truncated bool `json:"truncated"`
}

type OpenAPIAuthScheme struct {
	Name      string `json:"name"`
	Type      string `json:"type"`
	Scheme    string `json:"scheme,omitempty"`
	In        string `json:"in,omitempty"`
	ParamName string `json:"paramName,omitempty"`
}

type OpenAPIOperation struct {
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	OperationID string   `json:"operationId,omitempty"`
	Summary     string   `json:"summary"`
	Tags        []string `json:"tags"`
	// Auth names the security schemes this operation accepts; empty when it needs none.
	Auth       []string `json:"auth"`
	Deprecated bool     `json:"deprecated"`
}

type OpenAPIReadout struct {
	Source      string              `json:"source"`
	Title       string              `json:"title"`
	Version     string              `json:"version"`
	SpecVersion string              `json:"specVersion"`
	Servers     []string            `json:"servers"`
	AuthSchemes []OpenAPIAuthScheme `json:"authSchemes"`
	Operations  []OpenAPIOperation  `json:"operations"`
}

type MCPToolInfo struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Params      []string `json:"params"`
	Required    []string `json:"required"`
}

type MCPReadout struct {
	// Source is the stdio command or the remote URL.
	Source        string        `json:"source"`
	Transport     string        `json:"transport"`
	ServerName    string        `json:"serverName,omitempty"`
	ServerVersion string        `json:"serverVersion,omitempty"`
	Instructions  string        `json:"instructions,omitempty"`
	Tools         []MCPToolInfo `json:"tools"`
}

type SkillInfo struct {
	Path        string `json:"path"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

type DocsPage struct {
	// Location is a URL or a local file path.
	Location string `json:"location"`
	Title    string `json:"title"`
}

type MCPTarget struct {
	Command  string   `json:"command,omitempty"`
	URL      string   `json:"url,omitempty"`
	TokenEnv string   `json:"tokenEnv,omitempty"`
	Env      []string `json:"env,omitempty"`
}

type DocsInputs struct {
	Files []string `json:"files,omitempty"`
	URL   string   `json:"url,omitempty"`
}

// ProductInputs says where the product is; every field is optional. Relative paths resolve from the caller's cwd.
type ProductInputs struct {
	Domain string `json:"domain,omitempty"`
	Brand  string `json:"brand,omitempty"`
	// CLI lists commands to crawl, e.g. `stripe` or `npx -y @stripe/cli`.
	CLI     []string    `json:"cli,omitempty"`
	OpenAPI []string    `json:"openapi,omitempty"`
	MCP     []MCPTarget `json:"mcp,omitempty"`
	// Skills lists folders with SKILL.md, or folders of such folders.
	Skills []string    `json:"skills,omitempty"`
	Docs   *DocsInputs `json:"docs,omitempty"`
}

type ReaderError struct {
	Reader  string `json:"reader"`
	Source  string `json:"source"`
	Message string `json:"message"`
}

type ProductSummary struct {
	Domain  string           `json:"domain,omitempty"`
	Brand   string           `json:"brand,omitempty"`
	CLI     []CLIReadout     `json:"cli"`
	OpenAPI []OpenAPIReadout `json:"openapi"`
	MCP     []MCPReadout     `json:"mcp"`
	Skills  []SkillInfo      `json:"skills"`
	Docs    []DocsPage       `json:"docs"`
	Errors  []ReaderError    `json:"errors"`
}

type readError struct{ msg string }

func (e *readError) Error() string { return e.msg }
