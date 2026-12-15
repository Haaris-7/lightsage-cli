package readers

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

var (
	httpMethods  = []string{"get", "put", "post", "delete", "patch", "head", "options", "trace"}
	urlRe        = regexp.MustCompile(`(?i)^https?://`)
	specStart    = regexp.MustCompile(`(?im)^(?:openapi|swagger)\s*:`)
	paragraphGap = regexp.MustCompile(`\n\s*\n`)
)

const maxSpecBytes = 10_000_000

func IsURL(value string) bool { return urlRe.MatchString(value) }

// Doc is a parsed JSON or YAML object that keeps its keys' order.
type Doc struct{ n *yaml.Node }

func (d Doc) ok() bool { return d.n != nil }

func (d Doc) isObject() bool { return d.n != nil && d.n.Kind == yaml.MappingNode }

func (d Doc) Get(key string) Doc {
	if !d.isObject() {
		return Doc{}
	}
	for i := 0; i+1 < len(d.n.Content); i += 2 {
		if d.n.Content[i].Value == key {
			return Doc{resolve(d.n.Content[i+1])}
		}
	}
	return Doc{}
}

func resolve(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

type entry struct {
	key   string
	value Doc
}

func (d Doc) Entries() []entry {
	if !d.isObject() {
		return nil
	}
	out := []entry{}
	for i := 0; i+1 < len(d.n.Content); i += 2 {
		out = append(out, entry{d.n.Content[i].Value, Doc{resolve(d.n.Content[i+1])}})
	}
	return out
}

func (d Doc) Items() []Doc {
	if d.n == nil || d.n.Kind != yaml.SequenceNode {
		return nil
	}
	out := []Doc{}
	for _, c := range d.n.Content {
		out = append(out, Doc{resolve(c)})
	}
	return out
}

func (d Doc) isList() bool { return d.n != nil && d.n.Kind == yaml.SequenceNode }

// Str is the trimmed string value, or "" when it isn't a string.
func (d Doc) Str() string {
	if d.n == nil || d.n.Kind != yaml.ScalarNode || d.n.Tag != "!!str" {
		return ""
	}
	return strings.TrimSpace(d.n.Value)
}

// Text is any scalar's text, as String(value) would give it.
func (d Doc) Text() string {
	if d.n == nil || d.n.Kind != yaml.ScalarNode || d.n.Tag == "!!null" {
		return ""
	}
	return d.n.Value
}

func (d Doc) Bool() bool {
	return d.n != nil && d.n.Kind == yaml.ScalarNode && d.n.Tag == "!!bool" && d.n.Value == "true"
}

// ParseDoc parses JSON or YAML; it returns false when the text isn't an object (an HTML page, say).
func ParseDoc(text string) (Doc, bool) {
	stripped := strings.TrimLeft(text, "\ufeff \t\r\n")
	if stripped == "" || strings.HasPrefix(stripped, "<") {
		return Doc{}, false
	}
	if !json.Valid([]byte(stripped)) && !specStart.MatchString(head(stripped, 10_000)) {
		return Doc{}, false
	}
	var root yaml.Node
	if err := yaml.Unmarshal([]byte(stripped), &root); err != nil || len(root.Content) == 0 {
		return Doc{}, false
	}
	d := Doc{resolve(root.Content[0])}
	return d, d.isObject()
}

func IsOpenAPIDocument(d Doc) bool {
	if !d.isObject() || !d.Get("info").isObject() {
		return false
	}
	v3 := strings.HasPrefix(d.Get("openapi").Text(), "3.")
	v2 := d.Get("swagger").Text() == "2.0"
	return (v3 || v2) && (d.Get("paths").isObject() || d.Get("webhooks").isObject() || d.Get("components").isObject())
}

func servers(d Doc) []string {
	out := []string{}
	if list := d.Get("servers"); list.isList() {
		for _, s := range list.Items() {
			if u := s.Get("url").Str(); u != "" {
				out = append(out, u)
			}
		}
		return out
	}
	host := d.Get("host").Str()
	if host == "" {
		return out
	}
	schemes := []string{}
	for _, s := range d.Get("schemes").Items() {
		schemes = append(schemes, s.Text())
	}
	if len(schemes) == 0 {
		schemes = []string{"https"}
	}
	for _, s := range schemes {
		out = append(out, s+"://"+host+d.Get("basePath").Str())
	}
	return out
}

func authSchemes(d Doc) []OpenAPIAuthScheme {
	defs := d.Get("components").Get("securitySchemes")
	if !defs.isObject() {
		defs = d.Get("securityDefinitions")
	}
	out := []OpenAPIAuthScheme{}
	for _, e := range defs.Entries() {
		if !e.value.isObject() {
			continue
		}
		s := OpenAPIAuthScheme{Name: e.key, Type: e.value.Get("type").Str()}
		if s.Type == "" {
			s.Type = "unknown"
		}
		s.Scheme = strings.ToLower(e.value.Get("scheme").Str())
		s.In = e.value.Get("in").Str()
		s.ParamName = e.value.Get("name").Str()
		out = append(out, s)
	}
	return out
}

func securityNames(d Doc) ([]string, bool) {
	if !d.isList() {
		return nil, false
	}
	out := []string{}
	seen := map[string]bool{}
	for _, req := range d.Items() {
		for _, e := range req.Entries() {
			if !seen[e.key] {
				seen[e.key] = true
				out = append(out, e.key)
			}
		}
	}
	return out, true
}

func firstParagraph(text string) string {
	return strings.TrimSpace(whitespace.ReplaceAllString(paragraphGap.Split(text, 2)[0], " "))
}

// ReadOpenAPIDocument lists a spec's operations, servers and auth from an already-parsed document.
func ReadOpenAPIDocument(d Doc, source string) (OpenAPIReadout, error) {
	if !IsOpenAPIDocument(d) {
		return OpenAPIReadout{}, &readError{source + " isn't an OpenAPI 3 or Swagger 2 document"}
	}
	info := d.Get("info")
	global, _ := securityNames(d.Get("security"))
	if global == nil {
		global = []string{}
	}
	ops := []OpenAPIOperation{}
	for _, route := range d.Get("paths").Entries() {
		if !route.value.isObject() {
			continue
		}
		for _, method := range httpMethods {
			op := route.value.Get(method)
			if !op.isObject() {
				continue
			}
			summary := op.Get("summary").Str()
			if summary == "" {
				summary = op.Get("description").Str()
			}
			tags := []string{}
			for _, t := range op.Get("tags").Items() {
				tags = append(tags, t.Text())
			}
			auth, ok := securityNames(op.Get("security"))
			if !ok {
				auth = global
			}
			ops = append(ops, OpenAPIOperation{
				Method: strings.ToUpper(method), Path: route.key, OperationID: op.Get("operationId").Str(), Summary: firstParagraph(summary),
				Tags: tags, Auth: auth, Deprecated: op.Get("deprecated").Bool(),
			})
		}
	}
	version := info.Get("version").Str()
	if version == "" {
		version = info.Get("version").Text()
	}
	spec := d.Get("openapi").Str()
	if spec == "" {
		spec = d.Get("swagger").Str()
	}
	return OpenAPIReadout{
		Source: source, Title: info.Get("title").Str(), Version: version, SpecVersion: spec,
		Servers: servers(d), AuthSchemes: authSchemes(d), Operations: ops,
	}, nil
}

type LoadOpenAPIOptions struct {
	HTTP *http.Client
	// Dir is the folder relative paths resolve from.
	Dir     string
	Timeout time.Duration
}

func fetchText(ctx context.Context, url string, client *http.Client, timeout time.Duration) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json, application/yaml, text/yaml, */*")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "", &readError{fmt.Sprintf("%s returned HTTP %d", url, resp.StatusCode)}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxSpecBytes+1))
	if err != nil {
		return "", err
	}
	if len(data) > maxSpecBytes {
		return "", &readError{url + " is larger than 10 MB"}
	}
	return string(data), nil
}

// LoadOpenAPI loads an OpenAPI spec from a file path or an http(s) URL.
func LoadOpenAPI(ctx context.Context, source string, o LoadOpenAPIOptions) (OpenAPIReadout, error) {
	if o.HTTP == nil {
		o.HTTP = http.DefaultClient
	}
	if o.Timeout == 0 {
		o.Timeout = 20 * time.Second
	}
	var text string
	if IsURL(source) {
		t, err := fetchText(ctx, source, o.HTTP, o.Timeout)
		if err != nil {
			return OpenAPIReadout{}, err
		}
		text = t
	} else {
		file := source
		if !filepath.IsAbs(file) {
			file = filepath.Join(o.Dir, file)
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return OpenAPIReadout{}, err
		}
		text = string(data)
	}
	d, ok := ParseDoc(text)
	if !ok {
		return OpenAPIReadout{}, &readError{source + " isn't JSON or YAML"}
	}
	return ReadOpenAPIDocument(d, source)
}
