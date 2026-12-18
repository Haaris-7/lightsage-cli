package draft

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/lightsagehq/lightsage-cli/internal/local/readers"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type TemplateOptions struct {
	Domain string
	Brand  string
	Kinds  []types.EvalKind
	Inputs readers.ProductInputs
}

const todo = "TODO"

var (
	nonEnv     = regexp.MustCompile(`[^A-Z0-9]+`)
	edgeUnders = regexp.MustCompile(`^_+|_+$`)
	nonSlug    = regexp.MustCompile(`[^a-z0-9]+`)
	edgeDashes = regexp.MustCompile(`^-+|-+$`)
)

func envPrefix(brand string) string {
	p := edgeUnders.ReplaceAllString(nonEnv.ReplaceAllString(strings.ToUpper(brand), "_"), "")
	if p == "" {
		return "PRODUCT"
	}
	return p
}

type kv struct {
	k string
	v any
}

type obj []kv

func node(v any) *yaml.Node {
	switch x := v.(type) {
	case obj:
		n := &yaml.Node{Kind: yaml.MappingNode}
		for _, e := range x {
			n.Content = append(n.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: e.k}, node(e.v))
		}
		return n
	case []any:
		n := &yaml.Node{Kind: yaml.SequenceNode}
		for _, e := range x {
			n.Content = append(n.Content, node(e))
		}
		return n
	}
	var n yaml.Node
	_ = n.Encode(v)
	return &n
}

func strs(list []string) []any {
	out := []any{}
	for _, s := range list {
		out = append(out, s)
	}
	return out
}

// StarterYAML writes a starter lightsage.yaml with TODO placeholders, filled from whatever inputs were given.
func StarterYAML(o TemplateOptions) string {
	domain := o.Domain
	if domain == "" {
		domain = "example.com"
	}
	brand := o.Brand
	if brand == "" {
		brand = "TODO Brand"
		if o.Domain != "" {
			brand = BrandFromDomain(o.Domain)
		}
	}
	slug := edgeDashes.ReplaceAllString(nonSlug.ReplaceAllString(strings.ToLower(brand), "-"), "")
	if slug == "" {
		slug = "product"
	}
	keyEnv := envPrefix(brand) + "_TEST_KEY"
	in := o.Inputs
	kinds := o.Kinds
	if len(kinds) == 0 {
		kinds = []types.EvalKind{types.KindCustom}
	}
	var secrets []string
	addSecret := func(s string) {
		for _, x := range secrets {
			if x == s {
				return
			}
		}
		secrets = append(secrets, s)
	}
	evals := []any{}
	for _, kind := range kinds {
		what := string(kind)
		if kind == types.KindCustom {
			what = "product"
		}
		e := obj{
			{"id", fmt.Sprintf("%s-%s", kind, strings.ToLower(todo))},
			{"name", fmt.Sprintf("%s: %s task", todo, kind)},
			{"kind", string(kind)},
			{"prompt", fmt.Sprintf("%s: a task that uses %s's %s", todo, brand, what)},
			{"criteria", []any{"Pass if " + todo}},
			{"rules", []any{obj{{"type", "no_blocking_prompt"}}}},
		}
		switch kind {
		case types.KindCLI:
			cli := obj{}
			if len(in.CLI) > 0 {
				cli = append(cli, kv{"install", fmt.Sprintf("%s: command that installs %s", todo, in.CLI[0])}, kv{"bin", in.CLI[0]})
			} else {
				cli = append(cli, kv{"install", todo + ": command that installs your CLI"})
			}
			e = append(e, kv{"cli", cli})
		case types.KindAPI:
			addSecret(keyEnv)
			spec := "https://" + domain + "/openapi.json"
			if len(in.OpenAPI) > 0 {
				spec = in.OpenAPI[0]
			}
			e = append(e, kv{"api", obj{{"openapi", spec}, {"baseUrl", "https://api." + domain}, {"keyEnv", keyEnv}}})
		case types.KindSDK:
			e = append(e, kv{"sdk", obj{{"ecosystem", "npm"}, {"package", todo + "-package-name"}}})
		case types.KindMCP:
			var t readers.MCPTarget
			if len(in.MCP) > 0 {
				t = in.MCP[0]
			}
			if t.URL != "" {
				token := t.TokenEnv
				if token == "" {
					token = keyEnv
				}
				addSecret(token)
				e = append(e, kv{"mcp", obj{{"name", slug}, {"url", t.URL}, {"tokenEnv", token}}})
			} else {
				command := t.Command
				if command == "" {
					command = todo + ": command that starts your MCP server"
				}
				env := t.Env
				if env == nil {
					env = []string{keyEnv}
				}
				for _, n := range env {
					addSecret(n)
				}
				e = append(e, kv{"mcp", obj{{"name", slug}, {"command", command}, {"env", strs(env)}}})
			}
		case types.KindSkill:
			path := "./skills/" + slug
			if len(in.Skills) > 0 {
				path = in.Skills[0]
			}
			e = append(e, kv{"skill", obj{{"path", path}}})
		case types.KindDocs:
			if in.Docs != nil && (len(in.Docs.Files) > 0 || in.Docs.URL != "") {
				docs := obj{{"files", strs(in.Docs.Files)}}
				if in.Docs.URL != "" {
					docs = append(docs, kv{"url", in.Docs.URL})
				}
				e = append(e, kv{"docs", docs})
			} else {
				e = append(e, kv{"docs", obj{{"files", []any{}}, {"url", "https://docs." + domain}}})
			}
		}
		evals = append(evals, e)
	}
	competitors := []any{}
	preference := []any{}
	for _, letter := range []string{"A", "B", "C"} {
		name := "Competitor " + letter
		competitors = append(competitors, obj{{"name", name}, {"domain", fmt.Sprintf("%s-%s.example.com", strings.ToLower(todo), strings.ToLower(letter))}})
		preference = append(preference, obj{
			{"id", "vs-competitor-" + strings.ToLower(letter)},
			{"prompt", fmt.Sprintf("Should we use %s or %s, and why?", brand, name)},
			{"competitor", name},
		})
	}
	prompts := []any{}
	for i := 1; i <= 6; i++ {
		prompts = append(prompts, obj{
			{"id", fmt.Sprintf("prompt-%d", i)},
			{"topic", fmt.Sprintf("%s: topic %d", todo, i)},
			{"text", todo + ": a question a developer asks before choosing a tool, without naming the brand"},
		})
	}
	doc := obj{
		{"version", 1},
		{"brand", obj{{"name", brand}, {"domain", domain}, {"aliases", []any{}}}},
		{"competitors", competitors},
		{"agents", []any{}},
		{"samples", 3},
		{"parallel", 2},
		{"secrets", strs(secrets)},
		{"prompts", prompts},
		{"preference", preference},
		{"evals", evals},
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	_ = enc.Encode(node(doc))
	return "# yaml-language-server: $schema=" + SchemaURL + "\n" +
		"# Starter file: replace every TODO, then run `lightsage validate`.\n" +
		"# Or run `lightsage draft --print` and have your coding agent fill it in.\n" + b.String()
}
