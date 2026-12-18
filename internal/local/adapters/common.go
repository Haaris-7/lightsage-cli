package adapters

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

const MaxOutputChars = 50_000

// sink hands out seq numbers and collects the events one Push produces.
type sink struct {
	seq int
	out []types.Event
}

func (s *sink) emit(e types.Event) {
	s.seq++
	e.Seq = s.seq
	s.out = append(s.out, e)
}

func (s *sink) drain() []types.Event {
	out := s.out
	s.out = nil
	return out
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)

type obj = map[string]any

func parseJSONLine(line string) obj {
	trimmed := strings.TrimSpace(ansi.ReplaceAllString(line, ""))
	if !strings.HasPrefix(trimmed, "{") {
		return nil
	}
	var v any
	if json.Unmarshal([]byte(trimmed), &v) != nil {
		return nil
	}
	m, _ := v.(obj)
	return m
}

func rec(v any) obj {
	m, _ := v.(obj)
	return m
}

func recOrEmpty(v any) obj {
	if m, ok := v.(obj); ok {
		return m
	}
	return obj{}
}

func str(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func strOr(v any, fallback string) string {
	if s, ok := v.(string); ok {
		return s
	}
	return fallback
}

func num(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}

func clip(text string) string {
	if len(text) > MaxOutputChars {
		return text[:MaxOutputChars] + "\n[truncated]"
	}
	return text
}

func stringify(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	}
	data, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(data)
}

// contentText is the text of MCP/Anthropic-style content: a string, or a list of {type: "text", text} blocks.
func contentText(content any) string {
	switch t := content.(type) {
	case string:
		return t
	case []any:
		parts := []string{}
		for _, block := range t {
			if m := rec(block); m != nil {
				if s, ok := str(m["text"]); ok && s != "" {
					parts = append(parts, s)
				}
			}
		}
		return strings.Join(parts, "\n")
	case obj:
		if inner, ok := t["content"]; ok {
			return contentText(inner)
		}
	}
	return stringify(content)
}

var shellWrapper = regexp.MustCompile(`^(?:/[\w/]+/)?(?:bash|sh|zsh)\s+-l?c\s+(["'])([\s\S]*)["']\s*$`)

// UnwrapShell turns `/bin/bash -lc 'curl …'` into `curl …`.
func UnwrapShell(command string) string {
	trimmed := strings.TrimSpace(command)
	m := shellWrapper.FindStringSubmatch(trimmed)
	if m == nil || trimmed[len(strings.TrimRight(trimmed, " \t\n"))-1] != m[1][0] {
		return command
	}
	return m[2]
}

var mcpName = regexp.MustCompile(`^mcp__(.+?)__(.+)$`)

func splitMCPName(name string) (string, string, bool) {
	m := mcpName.FindStringSubmatch(name)
	if m == nil {
		return "", "", false
	}
	return m[1], m[2], true
}

func addPtr(a, b *float64) *float64 {
	if a == nil && b == nil {
		return nil
	}
	var sum float64
	if a != nil {
		sum += *a
	}
	if b != nil {
		sum += *b
	}
	return &sum
}

func addUsage(total, add types.Usage) types.Usage {
	return types.Usage{InputTokens: addPtr(total.InputTokens, add.InputTokens), OutputTokens: addPtr(total.OutputTokens, add.OutputTokens), CostUSD: addPtr(total.CostUSD, add.CostUSD)}
}

func usagePtr(u types.Usage) *types.Usage {
	if u.InputTokens == nil && u.OutputTokens == nil && u.CostUSD == nil {
		return nil
	}
	return &u
}

func sumOf(values ...any) *float64 {
	var total float64
	found := false
	for _, v := range values {
		if f, ok := num(v); ok {
			total += f
			found = true
		}
	}
	if !found {
		return nil
	}
	return &total
}

var resultListKeys = []string{"sources", "results", "references", "web", "organic", "items"}

var (
	listMDLink   = regexp.MustCompile(`(?m)^[ \t]*(?:\[\d+\]|\d+[.)]|[-*])[ \t]*\[([^\]\n]*)\]\((https?://[^\s)]+)\)`)
	listParenURL = regexp.MustCompile(`(?m)^[ \t]*(?:\[\d+\]|Source:)[ \t]*([^\n]*?)[ \t]*\((https?://[^\s)]+)\)[ \t]*$`)
	headingLink  = regexp.MustCompile(`(?m)^#{1,6}[ \t]+\[([^\]\n]*)\]\((https?://[^\s)]+)\)[ \t]*$`)
	exaURL       = regexp.MustCompile(`(?m)^(?:Title:[ \t]*([^\n]*)\n)?URL:[ \t]*(https?://\S+)`)
	httpPrefix   = regexp.MustCompile(`^https?://`)
)

func result(url, title string) types.SearchResult {
	return types.SearchResult{URL: url, Title: strings.TrimSpace(title)}
}

func fromMatches(re *regexp.Regexp, text string) []types.SearchResult {
	out := []types.SearchResult{}
	for _, m := range re.FindAllStringSubmatch(text, -1) {
		out = append(out, result(m[2], m[1]))
	}
	return out
}

func resultsFromText(text string) []types.SearchResult {
	first, _, _ := strings.Cut(strings.TrimLeft(text, " \t\n\r"), "\n")
	if headingLink.MatchString(first) {
		return fromMatches(headingLink, text)
	}
	for _, re := range []*regexp.Regexp{listMDLink, listParenURL, exaURL} {
		if found := fromMatches(re, text); len(found) > 0 {
			return found
		}
	}
	return nil
}

func resultsFromJSON(data any, depth int) []types.SearchResult {
	if depth > 3 {
		return nil
	}
	if m := rec(data); m != nil {
		found := []types.SearchResult{}
		for _, key := range resultListKeys {
			if l, ok := m[key].([]any); ok {
				found = append(found, resultsFromJSON(l, depth+1)...)
			}
		}
		if len(found) == 0 {
			switch m["data"].(type) {
			case obj, []any:
				return resultsFromJSON(m["data"], depth+1)
			}
		}
		return found
	}
	l, ok := data.([]any)
	if !ok {
		return nil
	}
	out := []types.SearchResult{}
	for _, item := range l {
		if s, ok := item.(string); ok {
			if httpPrefix.MatchString(s) {
				out = append(out, result(s, ""))
			}
			continue
		}
		m := rec(item)
		if m == nil {
			continue
		}
		if u, ok := str(m["url"]); ok && strings.TrimSpace(u) != "" {
			out = append(out, result(u, strOr(m["title"], "")))
		} else if chunk, ok := str(m["chunk"]); ok {
			out = append(out, resultsFromText(chunk)...)
		}
	}
	return out
}

// SearchResults reads the result pages a web search tool reports, in every format the harnesses use:
// JSON result lists (Codex), Claude Code's `Links: [{title, url}]`, `Source: Title (url)` lines (Pi),
// Exa's Title:/URL: pairs and OpenCode's heading-per-result Markdown.
func SearchResults(output any) []types.SearchResult {
	switch output.(type) {
	case obj, []any:
		return dedupe(resultsFromJSON(output, 0))
	}
	s, ok := output.(string)
	if !ok {
		return []types.SearchResult{}
	}
	text := strings.TrimSpace(s)
	if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		var data any
		if json.Unmarshal([]byte(text), &data) == nil {
			if found := resultsFromJSON(data, 0); len(found) > 0 {
				return dedupe(found)
			}
		}
	}
	if i := strings.Index(text, "Links: ["); i >= 0 {
		if found := resultsFromJSON(leadingJSONArray(text[i+len("Links: "):]), 0); len(found) > 0 {
			return dedupe(found)
		}
	}
	return dedupe(resultsFromText(text))
}

func leadingJSONArray(text string) any {
	depth := 0
	inString := false
	for i := 0; i < len(text); i++ {
		c := text[i]
		if inString {
			if c == '\\' {
				i++
			} else if c == '"' {
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '[', '{':
			depth++
		case ']', '}':
			depth--
			if depth == 0 {
				var v any
				if json.Unmarshal([]byte(text[:i+1]), &v) != nil {
					return nil
				}
				return v
			}
		}
	}
	return nil
}

func dedupe(results []types.SearchResult) []types.SearchResult {
	seen := map[string]bool{}
	out := []types.SearchResult{}
	for _, r := range results {
		if !seen[r.URL] {
			seen[r.URL] = true
			out = append(out, r)
		}
	}
	return out
}

var statusIn = regexp.MustCompile(`(?i)\b(?:status(?: code)?|HTTP/[\d.]+)[:\s]+([1-5]\d\d)\b`)

func httpStatusIn(text string) *int {
	m := statusIn.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	n, _ := strconv.Atoi(m[1])
	return &n
}

type toolKind struct {
	kind   string
	cmd    string
	query  string
	urls   []string
	server string
	tool   string
	args   any
}

type toolOutcome struct {
	output      string
	isError     bool
	exitCode    *int
	exitCodeSet bool
	timedOut    bool
	results     []types.SearchResult
	status      *int
	err         string
}

type base struct {
	callID string
	at     string
}

func (b base) event(e types.Event) types.Event {
	e.CallID = b.callID
	e.At = b.at
	return e
}

// emitToolOutcome gives every tool call a tool_result; shell, search, fetch and MCP calls also get their typed event.
func emitToolOutcome(s *sink, kind toolKind, o toolOutcome, b base) {
	output := clip(o.output)
	s.emit(b.event(types.Event{Type: "tool_result", Output: output, IsError: o.isError}))
	switch kind.kind {
	case "command":
		exit := o.exitCode
		if !o.exitCodeSet {
			if o.isError {
				exit = types.IntPtr(1)
			} else {
				exit = types.IntPtr(0)
			}
		}
		s.emit(b.event(types.Event{Type: "command", Cmd: kind.cmd, ExitCode: exit, Output: output, TimedOut: o.timedOut}))
	case "web_search":
		results := o.results
		if results == nil {
			results = SearchResults(o.output)
		}
		s.emit(b.event(types.Event{Type: "web_search", Query: kind.query, Results: results}))
	case "web_fetch":
		for _, u := range kind.urls {
			status := o.status
			if status == nil {
				head := o.output
				if len(head) > 500 {
					head = head[:500]
				}
				status = httpStatusIn(head)
			}
			s.emit(b.event(types.Event{Type: "web_fetch", URL: u, OK: !o.isError && (status == nil || *status < 400), Status: status}))
		}
	case "mcp":
		e := types.Event{Type: "mcp_call", Server: kind.server, Tool: kind.tool, Args: kind.args, Output: output, IsError: o.isError}
		if o.isError {
			e.Error = o.err
			if e.Error == "" {
				e.Error = firstLine(o.output)
			}
		}
		s.emit(b.event(e))
	}
}

func firstLine(text string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.TrimSpace(line) != "" {
			if len(line) > 500 {
				return line[:500]
			}
			return line
		}
	}
	return ""
}

func queryOf(input obj) string {
	queries := []string{}
	for _, q := range list(input["queries"]) {
		if s, ok := q.(string); ok {
			queries = append(queries, s)
		}
	}
	query := ""
	for _, key := range []string{"query", "q", "search_query"} {
		if s, ok := str(input[key]); ok {
			query = s
			break
		}
	}
	if len(queries) > 0 {
		for _, q := range queries {
			if q == query {
				return strings.Join(queries, " | ")
			}
		}
		if query == "" {
			return strings.Join(queries, " | ")
		}
		return strings.Join(append([]string{query}, queries...), " | ")
	}
	return query
}

func urlsOf(input obj) []string {
	all := []string{}
	if u, ok := str(input["url"]); ok {
		all = append(all, u)
	} else if u, ok := str(input["href"]); ok {
		all = append(all, u)
	}
	for _, u := range list(input["urls"]) {
		if s, ok := u.(string); ok {
			all = append(all, s)
		}
	}
	out := []string{}
	for _, u := range all {
		if httpPrefix.MatchString(u) {
			out = append(out, u)
		}
	}
	return out
}

func isoMillis(ms float64) string {
	return time.UnixMilli(int64(ms)).UTC().Format("2006-01-02T15:04:05.000Z")
}

// Parse runs a whole recorded output through an adapter.
func Parse(adapter types.Adapter, text string) []types.Event {
	p := adapter.NewParser()
	events := []types.Event{}
	for _, line := range strings.Split(text, "\n") {
		events = append(events, p.Push(strings.TrimSuffix(line, "\r"))...)
	}
	return append(events, p.End()...)
}

func For(h types.Harness) types.Adapter {
	switch h {
	case types.ClaudeCode:
		return ClaudeCode
	case types.Codex:
		return Codex
	case types.OpenCode:
		return NewOpenCode(nil)
	case types.Pi:
		return Pi
	}
	return nil
}
