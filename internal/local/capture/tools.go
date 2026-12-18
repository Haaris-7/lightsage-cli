package capture

import (
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

func set(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

var (
	FetchTools        = set("webfetch", "web_fetch", "fetch", "fetch_content", "web_extract", "read_url_content", "open_browser_url")
	OpenedResultTools = set("get_search_content")
	SearchTools       = set("websearch", "web_search", "search_web", "google_web_search")
	ShellTools        = set("bash", "shell", "local_shell", "exec", "exec_command", "run_shell_command", "run_command", "terminal")
	ReadTools         = set("read", "read_file", "view", "view_file", "cat")
	nonSearchActions  = set("open_page", "find_in_page", "find", "other")
	shellFetch        = regexp.MustCompile(`(?i)\b(?:curl|wget|requests\.|httpx|urllib|urlopen|aiohttp)`)
)

type input = map[string]any

func AsInput(v any) input {
	if m, ok := v.(map[string]any); ok {
		return m
	}
	return input{}
}

func ShellCommand(in input) string {
	cmd, ok := in["command"]
	if !ok || cmd == nil {
		cmd, ok = in["cmd"]
	}
	if !ok || cmd == nil {
		cmd = in["CommandLine"]
	}
	switch t := cmd.(type) {
	case []any:
		parts := make([]string, len(t))
		for i, p := range t {
			parts[i] = fmt.Sprint(p)
		}
		return strings.Join(parts, " ")
	case string:
		return t
	}
	return ""
}

func SearchQuery(in input) string {
	for _, k := range []string{"query", "searchTerm", "q"} {
		if s, ok := in[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	if l, ok := in["queries"].([]any); ok {
		parts := []string{}
		for _, q := range l {
			if s, ok := q.(string); ok {
				parts = append(parts, s)
			}
		}
		return strings.Join(parts, " | ")
	}
	return ""
}

func isNonSearchAction(in input) bool {
	s, ok := in["action_type"].(string)
	return ok && nonSearchActions[s]
}

func toString(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// FetchTargets lists the URLs a fetch tool was pointed at.
func FetchTargets(in input) []string {
	urls := []string{}
	targets := []any{}
	first := in["url"]
	if first == nil {
		first = in["Url"]
	}
	targets = append(targets, first)
	switch t := in["urls"].(type) {
	case nil:
	case []any:
		targets = append(targets, t...)
	default:
		targets = append(targets, t)
	}
	for _, target := range targets {
		value := strings.TrimSpace(toString(target))
		if isWholeURL(value) {
			if IsPageURL(value) {
				urls = append(urls, value)
			}
		} else {
			urls = append(urls, ExtractURLs(value)...)
		}
	}
	if p, ok := in["prompt"].(string); ok && len(urls) == 0 {
		urls = append(urls, ExtractURLs(p)...)
	}
	return urls
}

func ShellFetchURLs(command string) []string {
	if shellFetch.MatchString(command) {
		return ExtractURLs(command)
	}
	return nil
}

func openedResultURL(output any) []string {
	data := output
	if s, ok := output.(string); ok {
		data = parseJSON(s)
	}
	details := AsInput(AsInput(data)["details"])
	if u, ok := details["url"].(string); ok {
		return FetchTargets(input{"url": u})
	}
	return nil
}

// VisitedURLs lists the pages a tool call opened: fetch targets, a search whose whole query is a URL,
// downloads in shell commands.
func VisitedURLs(name string, in input, output any) []string {
	tool := strings.ToLower(name)
	switch {
	case OpenedResultTools[tool]:
		if t := FetchTargets(in); len(t) > 0 {
			return t
		}
		return openedResultURL(output)
	case FetchTools[tool]:
		return FetchTargets(in)
	case SearchTools[tool]:
		if u, ok := in["url"].(string); ok && in["action_type"] == "open_page" {
			return FetchTargets(input{"url": u})
		}
		query := strings.TrimSpace(toString(in["query"]))
		found := ExtractURLs(query)
		if len(found) == 1 && CleanURL(query) == found[0] {
			return found
		}
		return nil
	case ShellTools[tool]:
		return ShellFetchURLs(ShellCommand(in))
	}
	return nil
}

type page struct {
	url   string
	title string
}

var (
	resultListKeys  = []string{"sources", "results", "references", "web", "organic", "items"}
	listMDLink      = regexp.MustCompile(`(?m)^[ \t]*(?:\[\d+\]|\d+[.)]|[-*])[ \t]*\[([^\]\n]*)\]\((https?://[^\s)]+)\)`)
	listParenURL    = regexp.MustCompile(`(?m)^[ \t]*(?:\[\d+\]|Source:)[ \t]*([^\n]*?)[ \t]*\((https?://[^\s)]+)\)[ \t]*$`)
	headingLink     = regexp.MustCompile(`(?m)^#{1,6}[ \t]+\[([^\]\n]*)\]\((https?://[^\s)]+)\)[ \t]*$`)
	exaURL          = regexp.MustCompile(`(?m)^(?:Title:[ \t]*([^\n]*)\n)?URL:[ \t]*(https?://\S+)`)
	untrustedMarker = regexp.MustCompile(`(?m)<<<(?:END_)?EXTERNAL_UNTRUSTED_CONTENT[^>]*>>>|^Source: Web Search\n---\n?`)
	ddgResult       = regexp.MustCompile(`(?i)href=["']?(?:https?:)?//duckduckgo\.com/l/\?([^"'\s>]+)["']?[^>]*>([\s\S]*?)</a>`)
	ddgUddg         = regexp.MustCompile(`(?:https?:)?//duckduckgo\.com/l/\?[^\s"'<>)]*?uddg=([^&\s"'<>)]+)`)
	tag             = regexp.MustCompile(`<[^>]+>`)
	mdLinkTitled    = regexp.MustCompile(`\[([^\]\n]{1,300})\]\((https?://[^\s)]+)\)`)
	jsonChunk       = regexp.MustCompile(`"chunk"\s*:\s*"((?:[^"\\]|\\.)*)`)
	jsonResultObj   = regexp.MustCompile(`\{[^{}]*?"url"\s*:\s*"(https?://[^"\\]+)"[^{}]*`)
	jsonTitle       = regexp.MustCompile(`"title"\s*:\s*"((?:[^"\\]|\\.)*)"`)
)

func cleanTitle(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(untrustedMarker.ReplaceAllString(s, ""))
}

func pagesFrom(re *regexp.Regexp, text string) []page {
	out := []page{}
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out = append(out, page{m[2], cleanTitle(m[1])})
	}
	return out
}

func pagesFromText(text string) []page {
	first, _, _ := strings.Cut(strings.TrimLeft(text, " \t\r\n"), "\n")
	if headingLink.MatchString(first) {
		return pagesFrom(headingLink, text)
	}
	for _, re := range []*regexp.Regexp{listMDLink, listParenURL, exaURL} {
		if p := pagesFrom(re, text); len(p) > 0 {
			return p
		}
	}
	return nil
}

func pagesFromJSON(data any, depth int) []page {
	if depth > 3 {
		return nil
	}
	if m, ok := data.(map[string]any); ok {
		pages := []page{}
		for _, k := range resultListKeys {
			if l, ok := m[k].([]any); ok {
				pages = append(pages, pagesFromJSON(l, depth+1)...)
			}
		}
		if len(pages) == 0 {
			switch m["data"].(type) {
			case map[string]any, []any:
				pages = pagesFromJSON(m["data"], depth+1)
			}
		}
		return pages
	}
	l, ok := data.([]any)
	if !ok {
		return nil
	}
	pages := []page{}
	for _, item := range l {
		if s, ok := item.(string); ok {
			pages = append(pages, page{s, ""})
			continue
		}
		rec := AsInput(item)
		if u, ok := rec["url"].(string); ok && strings.TrimSpace(u) != "" {
			pages = append(pages, page{u, cleanTitle(rec["title"])})
		} else if chunk, ok := rec["chunk"].(string); ok {
			pages = append(pages, pagesFromText(chunk)...)
		}
	}
	return pages
}

type undefined struct{}

func parseJSON(text string) any {
	var v any
	if json.Unmarshal([]byte(text), &v) != nil {
		return undefined{}
	}
	return v
}

func leadingJSON(text string) any {
	if text == "" || (text[0] != '{' && text[0] != '[') {
		return undefined{}
	}
	depth := 0
	inString := false
	for i := 0; i < len(text); i++ {
		ch := text[i]
		if inString {
			if ch == '\\' {
				i++
			} else if ch == '"' {
				inString = false
			}
		} else if ch == '"' {
			inString = true
		} else if ch == '{' || ch == '[' {
			depth++
		} else if ch == '}' || ch == ']' {
			depth--
			if depth == 0 {
				return parseJSON(text[:i+1])
			}
		}
	}
	return undefined{}
}

func jsonInText(text string) any {
	if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		if whole := parseJSON(text); whole != (undefined{}) {
			return whole
		}
	}
	start := strings.Index(text, "\n{")
	if start < 0 || start > 1000 {
		return undefined{}
	}
	return leadingJSON(text[start+1:])
}

func jsonString(raw string) string {
	cut := strings.LastIndex(raw, "\\")
	candidates := []string{raw, strings.TrimRight(raw, "\\")}
	if cut >= 0 {
		candidates = append(candidates, raw[:cut])
	} else {
		candidates = append(candidates, raw)
	}
	for _, body := range candidates {
		if s, ok := parseJSON(`"` + body + `"`).(string); ok {
			return s
		}
	}
	return raw
}

func pagesFromCutJSON(text string) []page {
	pages := []page{}
	for _, m := range jsonChunk.FindAllStringSubmatch(text, -1) {
		pages = append(pages, pagesFromText(jsonString(m[1]))...)
	}
	if len(pages) > 0 {
		return pages
	}
	for _, m := range jsonResultObj.FindAllStringSubmatch(text, -1) {
		title := ""
		if t := jsonTitle.FindStringSubmatch(m[0]); t != nil {
			title = cleanTitle(jsonString(t[1]))
		}
		pages = append(pages, page{m[1], title})
	}
	return pages
}

func searchOutputPages(output any) []page {
	switch output.(type) {
	case map[string]any, []any:
		return pagesFromJSON(output, 0)
	}
	s, ok := output.(string)
	if !ok {
		return nil
	}
	text := strings.TrimSpace(s)
	data := jsonInText(text)
	if data != (undefined{}) {
		if p := pagesFromJSON(data, 0); len(p) > 0 {
			return p
		}
	} else if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		if p := pagesFromCutJSON(text); len(p) > 0 {
			return p
		}
	}
	if i := strings.Index(text, "Links: "); i >= 0 && strings.HasPrefix(text[i+7:], "[") {
		if l, ok := leadingJSON(text[i+7:]).([]any); ok {
			if p := pagesFromJSON(l, 0); len(p) > 0 {
				return p
			}
		}
	}
	return pagesFromText(text)
}

func resultsPageLinks(output any) []page {
	s, ok := output.(string)
	if !ok {
		return nil
	}
	pages := []page{}
	for _, m := range ddgResult.FindAllStringSubmatch(s, -1) {
		params, _ := url.ParseQuery(html.UnescapeString(m[1]))
		target := params.Get("uddg")
		title := strings.TrimSpace(html.UnescapeString(tag.ReplaceAllString(m[2], "")))
		if target != "" {
			pages = append(pages, page{target, title})
		}
	}
	if len(pages) == 0 {
		for _, m := range ddgUddg.FindAllStringSubmatch(s, -1) {
			raw := html.UnescapeString(m[1])
			if decoded, err := url.QueryUnescape(raw); err == nil {
				raw = decoded
			}
			pages = append(pages, page{raw, ""})
		}
	}
	if len(pages) == 0 {
		for _, m := range mdLinkTitled.FindAllStringSubmatch(s, -1) {
			if u := UnwrapRedirect(m[2]); u != "" && u != m[2] {
				pages = append(pages, page{m[2], cleanTitle(m[1])})
			}
		}
	}
	return pages
}

// normalizeResults keeps real page URLs once each, unwrapping search-engine redirects.
func normalizeResults(pages []page) []types.SearchResult {
	out := []types.SearchResult{}
	index := map[string]int{}
	for _, p := range pages {
		u := UnwrapRedirect(CleanURL(strings.TrimSpace(p.url)))
		if u == "" || !isWholeURL(u) || !IsPageURL(u) || IsSearchResultsPage(u) || IsImageServiceURL(u) {
			continue
		}
		if i, ok := index[u]; ok {
			if p.title != "" && out[i].Title == "" {
				out[i].Title = p.title
			}
			continue
		}
		index[u] = len(out)
		out = append(out, types.SearchResult{URL: u, Title: p.title})
	}
	return out
}

// SearchResults lists the pages a web search tool call returned, from its output (or Grok's input.sources).
func SearchResults(in input, output any) []types.SearchResult {
	pages := searchOutputPages(output)
	if l, ok := in["sources"].([]any); ok && len(pages) == 0 {
		pages = pagesFromJSON(l, 0)
	}
	return normalizeResults(pages)
}

// FetchedResultsPageResults lists organic results in a search engine results page the agent fetched itself.
func FetchedResultsPageResults(output any) []types.SearchResult {
	return normalizeResults(resultsPageLinks(output))
}
