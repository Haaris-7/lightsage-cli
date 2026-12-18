package config

import (
	"fmt"
	"net/url"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/agents"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

var EnvName = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*$`)

// regexLikeURL spots a page_read url written as a regex or glob: a backslash, | ^ * [ ] { }, or the `/word/i` form.
var regexLikeURL = regexp.MustCompile(`[\\|^*\[\]{}]|^/[^/]+/[gimsuy]+$`)

type ValidateOptions struct {
	// BaseDir is the folder relative paths resolve from. Without it, local paths aren't checked.
	BaseDir           string
	AllowOutsidePaths bool
}

type validator struct {
	issues []types.ConfigIssue
	opts   ValidateOptions
}

func (v *validator) error(path, format string, args ...any) {
	v.issues = append(v.issues, types.ConfigIssue{Severity: "error", Path: path, Message: fmt.Sprintf(format, args...)})
}

func (v *validator) warn(path, format string, args ...any) {
	v.issues = append(v.issues, types.ConfigIssue{Severity: "warning", Path: path, Message: fmt.Sprintf(format, args...)})
}

func Validate(c *types.Config, opts ValidateOptions) []types.ConfigIssue {
	v := &validator{opts: opts, issues: []types.ConfigIssue{}}
	seen := map[string]string{}
	check := func(section string, i int, id string) {
		if first, ok := seen[id]; ok {
			v.error(fmt.Sprintf("%s.%d.id", section, i), "Duplicate id %q (first used at %s)", id, first)
		} else {
			seen[id] = fmt.Sprintf("%s.%d", section, i)
		}
	}
	for i, p := range c.Prompts {
		check("prompts", i, p.ID)
	}
	for i, p := range c.Preference {
		check("preference", i, p.ID)
	}
	for i, e := range c.Evals {
		check("evals", i, e.ID)
	}

	names := map[string]bool{}
	for i, comp := range c.Competitors {
		key := strings.ToLower(comp.Name)
		if names[key] {
			v.error(fmt.Sprintf("competitors.%d.name", i), "Duplicate competitor %q", comp.Name)
		}
		names[key] = true
		if key == strings.ToLower(c.Brand.Name) {
			v.error(fmt.Sprintf("competitors.%d.name", i), "A competitor can't be the brand itself")
		}
	}

	seenAgents := map[types.AgentID]bool{}
	for i, id := range c.Agents {
		if seenAgents[id] {
			v.error(fmt.Sprintf("agents.%d", i), "Duplicate agent %q", id)
		}
		seenAgents[id] = true
		if ref, ok := agents.ParseID(string(id)); ok && !agents.IsKnown(ref) && !strings.Contains(ref.Model, "/") {
			v.warn(fmt.Sprintf("agents.%d", i), "Unknown model %q for %s; the run may fail", ref.Model, ref.Harness)
		}
	}

	secrets := map[string]bool{}
	for i, name := range c.Secrets {
		if !EnvName.MatchString(name) {
			v.error(fmt.Sprintf("secrets.%d", i), "%q isn't an env var name. List names like STRIPE_TEST_KEY, never values", name)
		}
		if secrets[name] {
			v.warn(fmt.Sprintf("secrets.%d", i), "Duplicate secret %q", name)
		}
		secrets[name] = true
	}

	for i, f := range c.FailOn {
		if _, _, err := ParseThreshold(f); err != nil {
			v.error(fmt.Sprintf("failOn.%d", i), "%s", err.Error())
		}
	}

	brand := c.Brand.Entity()
	for i, p := range c.Prompts {
		if !p.Branded && Mentions(p.Text, brand) {
			v.error(fmt.Sprintf("prompts.%d.text", i), "Unbranded prompt names %s. Remove it, or set branded: true", c.Brand.Name)
		}
	}

	for i, p := range c.Preference {
		at := fmt.Sprintf("preference.%d", i)
		idx := -1
		for j, comp := range c.Competitors {
			if strings.EqualFold(comp.Name, p.Competitor) {
				idx = j
				break
			}
		}
		if idx < 0 {
			v.error(at+".competitor", "%q isn't in competitors", p.Competitor)
			continue
		}
		comp := c.Competitors[idx]
		if !Mentions(p.Prompt, brand) {
			v.error(at+".prompt", "Prompt must name %s", c.Brand.Name)
		}
		if !Mentions(p.Prompt, comp.Entity()) {
			v.error(at+".prompt", "Prompt must name %s", comp.Name)
		}
		others := []string{}
		for j, o := range c.Competitors {
			if j != idx && Mentions(p.Prompt, o.Entity()) {
				others = append(others, o.Name)
			}
		}
		if len(others) > 0 {
			v.error(at+".prompt", "Prompt must name one competitor, but also names %s", strings.Join(others, ", "))
		}
	}

	for i, e := range c.Evals {
		v.eval(e, fmt.Sprintf("evals.%d", i), secrets)
	}
	v.placeholders(reflect.ValueOf(c), "", "")
	if len(c.Prompts)+len(c.Preference)+len(c.Evals) == 0 {
		v.warn("", "Nothing to run: add prompts, preference evals or evals")
	}
	return v.issues
}

func isURL(value string) bool {
	u, err := url.Parse(value)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

func (v *validator) local(field, value, kind string) {
	if v.opts.BaseDir == "" || isURL(value) {
		return
	}
	if !v.opts.AllowOutsidePaths && !IsInsideDir(v.opts.BaseDir, value) {
		v.error(field, "%s", OutsidePathMessage(value))
		return
	}
	info, ok := exists(resolve(v.opts.BaseDir, value))
	if !ok {
		v.error(field, "%s doesn't exist", value)
		return
	}
	if kind == "dir" && !info.IsDir() {
		v.error(field, "%s isn't a folder", value)
	}
	if kind == "file" && info.IsDir() {
		v.error(field, "%s is a folder, not a file", value)
	}
}

func (v *validator) eval(e types.CustomEval, at string, secrets map[string]bool) {
	if len(e.Criteria) == 0 && len(e.Rules) == 0 {
		v.error(at, "Add at least one criterion or rule")
	}
	for j, r := range e.Rules {
		if r.Pattern != "" {
			if _, err := regexp.Compile(r.Pattern); err != nil {
				v.error(fmt.Sprintf("%s.rules.%d.pattern", at, j), "Invalid regular expression: %s", r.Pattern)
			}
		}
		if r.Type == "page_read" && regexLikeURL.MatchString(r.URL) {
			v.error(fmt.Sprintf("%s.rules.%d.url", at, j), "%q looks like a regex, but url is matched as plain text. Use a domain or URL prefix, such as docs.example.com/api", r.URL)
		}
	}
	secret := func(field, name string) {
		if name == "" {
			return
		}
		if !EnvName.MatchString(name) {
			v.error(field, "%q isn't an env var name", name)
		} else if !secrets[name] {
			v.error(field, "Add %s to secrets so it can be passed in", name)
		}
	}
	checkURL := func(field, value string) {
		if value != "" && !isURL(value) {
			v.error(field, "%q isn't an http(s) URL", value)
		}
	}
	exactlyOne := func(field string, names []string, values ...string) {
		set := 0
		for _, val := range values {
			if val != "" {
				set++
			}
		}
		if set != 1 {
			v.error(field, "Set exactly one of %s", strings.Join(names, ", "))
		}
	}
	switch e.Kind {
	case types.KindCLI:
		exactlyOne(at+".cli", []string{"install", "binaryDir", "tarball"}, e.CLI.Install, e.CLI.BinaryDir, e.CLI.Tarball)
		if e.CLI.BinaryDir != "" {
			v.local(at+".cli.binaryDir", e.CLI.BinaryDir, "dir")
		}
		if e.CLI.Tarball != "" {
			v.local(at+".cli.tarball", e.CLI.Tarball, "file")
		}
	case types.KindAPI:
		checkURL(at+".api.baseUrl", e.API.BaseURL)
		v.local(at+".api.openapi", e.API.OpenAPI, "file")
		secret(at+".api.keyEnv", e.API.KeyEnv)
	case types.KindSDK:
		exactlyOne(at+".sdk", []string{"package", "path"}, e.SDK.Package, e.SDK.Path)
		if e.SDK.Path != "" {
			v.local(at+".sdk.path", e.SDK.Path, "any")
		}
	case types.KindMCP:
		exactlyOne(at+".mcp", []string{"command", "url"}, e.MCP.Command, e.MCP.URL)
		checkURL(at+".mcp.url", e.MCP.URL)
		if e.MCP.URL != "" && e.MCP.TokenEnv == "" {
			v.error(at+".mcp.tokenEnv", "A remote MCP server needs tokenEnv. OAuth-only servers aren't supported locally yet; use hosted Lightsage")
		}
		if e.MCP.Command != "" && e.MCP.TokenEnv != "" {
			v.error(at+".mcp.tokenEnv", "tokenEnv is for remote servers; pass stdio server keys in env")
		}
		secret(at+".mcp.tokenEnv", e.MCP.TokenEnv)
		for j, name := range e.MCP.Env {
			secret(fmt.Sprintf("%s.mcp.env.%d", at, j), name)
		}
	case types.KindSkill:
		v.local(at+".skill.path", e.Skill.Path, "dir")
		if v.opts.BaseDir != "" {
			if _, ok := exists(resolve(v.opts.BaseDir, e.Skill.Path)); ok {
				v.local(at+".skill.path", filepath.Join(e.Skill.Path, "SKILL.md"), "file")
			}
		}
	case types.KindDocs:
		if len(e.Docs.Files) == 0 && e.Docs.URL == "" {
			v.error(at+".docs", "Set files, url or both")
		}
		checkURL(at+".docs.url", e.Docs.URL)
		for j, f := range e.Docs.Files {
			v.local(fmt.Sprintf("%s.docs.files.%d", at, j), f, "any")
		}
	case types.KindCustom:
		if len(e.Criteria) == 0 {
			v.error(at+".criteria", "Custom evals need at least one criterion")
		}
	}
}
