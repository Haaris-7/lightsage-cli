package readers

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/config"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type ReadProductOptions struct {
	// Exec runs the `--help` crawl. Default: on this machine with a clean env.
	Exec       Exec
	HTTP       *http.Client
	Getenv     func(string) (string, bool)
	Dir        string
	Crawl      CrawlOptions
	MCPTimeout time.Duration
}

// MCPTargetOf reads a target given as a URL or a command line.
func MCPTargetOf(s string) MCPTarget {
	if IsURL(s) {
		return MCPTarget{URL: s}
	}
	return MCPTarget{Command: s}
}

// ReadProduct reads the product without an LLM. A reader that fails adds to Errors instead of failing the read.
func ReadProduct(ctx context.Context, in ProductInputs, o ReadProductOptions) ProductSummary {
	if o.Dir == "" {
		o.Dir, _ = os.Getwd()
	}
	if o.Getenv == nil {
		o.Getenv = os.LookupEnv
	}
	if o.Exec == nil {
		o.Exec = HostExec(HostExecOptions{Dir: o.Dir})
	}
	summary := ProductSummary{Domain: in.Domain, Brand: in.Brand, CLI: []CLIReadout{}, OpenAPI: []OpenAPIReadout{}, MCP: []MCPReadout{}, Skills: []SkillInfo{}, Docs: []DocsPage{}, Errors: []ReaderError{}}
	var mu sync.Mutex
	var wg sync.WaitGroup
	attempt := func(reader, source string, work func() (func(), error)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			add, err := work()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				summary.Errors = append(summary.Errors, ReaderError{Reader: reader, Source: source, Message: err.Error()})
				return
			}
			add()
		}()
	}
	for _, cli := range unique(in.CLI) {
		attempt("cli", cli, func() (func(), error) {
			argv, err := SplitCommand(cli)
			if err != nil {
				return nil, err
			}
			r, err := CrawlCLI(ctx, argv, cli, o.Exec, o.Crawl)
			return func() { summary.CLI = append(summary.CLI, r) }, err
		})
	}
	for _, spec := range unique(in.OpenAPI) {
		attempt("openapi", spec, func() (func(), error) {
			r, err := LoadOpenAPI(ctx, spec, LoadOpenAPIOptions{HTTP: o.HTTP, Dir: o.Dir})
			return func() { summary.OpenAPI = append(summary.OpenAPI, r) }, err
		})
	}
	for _, t := range in.MCP {
		source := t.URL
		if source == "" {
			source = t.Command
		}
		attempt("mcp", source, func() (func(), error) {
			var r MCPReadout
			var err error
			if t.URL != "" {
				r, err = ListRemoteMCPTools(ctx, t.URL, RemoteMCPOptions{TokenEnv: t.TokenEnv, Getenv: o.Getenv, HTTP: o.HTTP, Timeout: o.MCPTimeout})
			} else {
				argv, splitErr := SplitCommand(t.Command)
				if splitErr != nil {
					return nil, splitErr
				}
				r, err = ListStdioMCPTools(ctx, argv, t.Command, StdioMCPOptions{EnvNames: t.Env, Getenv: o.Getenv, Dir: o.Dir, Timeout: o.MCPTimeout})
			}
			return func() { summary.MCP = append(summary.MCP, r) }, err
		})
	}
	for _, dir := range unique(in.Skills) {
		attempt("skills", dir, func() (func(), error) {
			found, err := FindSkills(absFrom(o.Dir, dir), 2)
			if err != nil {
				return nil, err
			}
			if len(found) == 0 {
				return nil, &readError{"No SKILL.md in " + dir}
			}
			for i := range found {
				found[i].Path = displayPath(o.Dir, found[i].Path)
			}
			return func() { summary.Skills = append(summary.Skills, found...) }, nil
		})
	}
	if in.Docs != nil {
		if files := unique(in.Docs.Files); len(files) > 0 {
			attempt("docs", strings.Join(files, ", "), func() (func(), error) {
				pages, err := ReadDocsFiles(files, o.Dir)
				return func() { summary.Docs = append(summary.Docs, pages...) }, err
			})
		}
		if u := in.Docs.URL; u != "" {
			attempt("docs", u, func() (func(), error) {
				pages := ReadDocsURL(ctx, u, o.HTTP, 0)
				return func() { summary.Docs = append(summary.Docs, pages...) }, nil
			})
		}
	}
	wg.Wait()
	return summary
}

func displayPath(dir, full string) string {
	rel, err := filepath.Rel(absFrom(dir, "."), full)
	if err != nil || strings.HasPrefix(rel, "..") || filepath.IsAbs(rel) {
		return full
	}
	return rel
}

func unique(values []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

// InputsFromConfig lists the product inputs an existing lightsage.yaml already names. Paths resolve from
// baseDir; ones outside it are left out unless allowOutside.
func InputsFromConfig(c *types.Config, baseDir string, allowOutside bool) ProductInputs {
	allowed := func(p string) bool { return IsURL(p) || allowOutside || config.IsInsideDir(baseDir, p) }
	at := func(p string) string {
		if IsURL(p) {
			return p
		}
		return absFrom(baseDir, p)
	}
	in := ProductInputs{Domain: c.Brand.Domain, Brand: c.Brand.Name, CLI: []string{}, OpenAPI: []string{}, MCP: []MCPTarget{}, Skills: []string{}}
	var docsFiles []string
	docsURL := ""
	mcpSeen := map[string]bool{}
	for _, e := range c.Evals {
		switch {
		case e.Kind == types.KindCLI && e.CLI != nil && e.CLI.Bin != "" && (e.CLI.BinaryDir == "" || allowed(e.CLI.BinaryDir)):
			if e.CLI.BinaryDir != "" {
				in.CLI = append(in.CLI, filepath.Join(at(e.CLI.BinaryDir), e.CLI.Bin))
			} else {
				in.CLI = append(in.CLI, e.CLI.Bin)
			}
		case e.Kind == types.KindAPI && e.API != nil && allowed(e.API.OpenAPI):
			in.OpenAPI = append(in.OpenAPI, at(e.API.OpenAPI))
		case e.Kind == types.KindMCP && e.MCP != nil:
			key := e.MCP.URL
			if key == "" {
				key = e.MCP.Command
			}
			if mcpSeen[key] {
				continue
			}
			mcpSeen[key] = true
			if e.MCP.URL != "" {
				in.MCP = append(in.MCP, MCPTarget{URL: e.MCP.URL, TokenEnv: e.MCP.TokenEnv})
			} else {
				env := e.MCP.Env
				if env == nil {
					env = []string{}
				}
				in.MCP = append(in.MCP, MCPTarget{Command: e.MCP.Command, Env: env})
			}
		case e.Kind == types.KindSkill && e.Skill != nil && allowed(e.Skill.Path):
			in.Skills = append(in.Skills, at(e.Skill.Path))
		case e.Kind == types.KindDocs && e.Docs != nil:
			for _, f := range e.Docs.Files {
				if allowed(f) {
					docsFiles = append(docsFiles, at(f))
				}
			}
			if docsURL == "" {
				docsURL = e.Docs.URL
			}
		}
	}
	if len(docsFiles) > 0 || docsURL != "" {
		in.Docs = &DocsInputs{Files: docsFiles, URL: docsURL}
		if in.Docs.Files == nil {
			in.Docs.Files = []string{}
		}
	}
	in.CLI, in.OpenAPI, in.Skills = unique(in.CLI), unique(in.OpenAPI), unique(in.Skills)
	return in
}

func MergeInputs(all ...ProductInputs) ProductInputs {
	out := ProductInputs{}
	for _, in := range all {
		if out.Domain == "" {
			out.Domain = in.Domain
		}
		if out.Brand == "" {
			out.Brand = in.Brand
		}
		out.CLI = append(out.CLI, in.CLI...)
		out.OpenAPI = append(out.OpenAPI, in.OpenAPI...)
		out.MCP = append(out.MCP, in.MCP...)
		out.Skills = append(out.Skills, in.Skills...)
		if in.Docs != nil {
			files := []string{}
			url := ""
			if out.Docs != nil {
				files = append(files, out.Docs.Files...)
				url = out.Docs.URL
			}
			files = append(files, in.Docs.Files...)
			if url == "" {
				url = in.Docs.URL
			}
			out.Docs = &DocsInputs{Files: files, URL: url}
		}
	}
	return out
}
