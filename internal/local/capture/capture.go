package capture

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

var (
	typed      = set("web_search", "web_fetch", "command", "mcp_call", "http_call")
	skillFile  = regexp.MustCompile(`(?i)(?:^|[/\s"'])skills/([^/\s"']+)/SKILL\.md\b`)
	mcpTool    = regexp.MustCompile(`^mcp__(.+?)__(.+)$`)
	exitCodeRe = regexp.MustCompile(`(?im)^(?:exit code|exit status|process exited with code|exited with code)[:\s]+(-?\d+)`)
	rawTimeout = regexp.MustCompile(`(?i)\b(?:command )?timed out\b`)
	mdLink     = regexp.MustCompile(`\[([^\]\n]{0,300})\]\((https?://[^\s)]+)\)`)
	bareURL    = regexp.MustCompile("https?://[^\\s\"'<>\\])+,`;|]+")
)

// FinalAnswer is the agent's final answer: the final event, else the last assistant message.
func FinalAnswer(t types.Transcript) (string, int, bool) {
	for i := len(t.Events) - 1; i >= 0; i-- {
		e := t.Events[i]
		if e.Type == "final" && strings.TrimSpace(e.Text) != "" {
			return e.Text, e.Seq, true
		}
	}
	for i := len(t.Events) - 1; i >= 0; i-- {
		e := t.Events[i]
		if e.Type == "message" && e.Role == "assistant" && strings.TrimSpace(e.Text) != "" {
			return e.Text, e.Seq, true
		}
	}
	return "", 0, false
}

// CitedPages lists the links in an answer, markdown links first with their titles.
func CitedPages(text string, seq int) []types.CapturePage {
	pages := []types.CapturePage{}
	index := map[string]int{}
	add := func(raw, title string) {
		u := CleanURL(raw)
		if !IsPageURL(u) || IsImageServiceURL(u) {
			return
		}
		if i, ok := index[u]; ok {
			if title != "" && pages[i].Title == "" {
				pages[i].Title = title
			}
			return
		}
		index[u] = len(pages)
		pages = append(pages, types.CapturePage{Seq: seq, URL: u, Title: title})
	}
	for _, m := range mdLink.FindAllStringSubmatch(text, -1) {
		add(m[2], strings.TrimSpace(m[1]))
	}
	for _, m := range bareURL.FindAllString(mdLink.ReplaceAllString(text, " "), -1) {
		add(m, "")
	}
	return pages
}

func exitCodeFrom(result *types.Event) *int {
	if result == nil {
		return nil
	}
	if m := exitCodeRe.FindStringSubmatch(result.Output); m != nil {
		n, _ := strconv.Atoi(m[1])
		return &n
	}
	if result.IsError {
		return types.IntPtr(1)
	}
	return types.IntPtr(0)
}

func empty() types.Capture {
	return types.Capture{
		Searches: []types.CaptureSearch{}, PagesRead: []types.CapturePage{}, PagesCited: []types.CapturePage{}, Mentions: []types.BrandMention{},
		Commands: []types.CaptureCommand{}, MCPCalls: []types.CaptureMCPCall{}, HTTPCalls: []types.CaptureHTTPCall{}, SkillsUsed: []types.CaptureSkill{},
	}
}

func Empty() types.Capture { return empty() }

type capturer struct {
	out types.Capture
}

func (c *capturer) readPage(seq int, u string) {
	if !IsSearchResultsPage(u) {
		c.out.PagesRead = append(c.out.PagesRead, types.CapturePage{Seq: seq, URL: u})
	}
}

func (c *capturer) addSkill(seq int, skill string) {
	for _, s := range c.out.SkillsUsed {
		if s.Skill == skill {
			return
		}
	}
	c.out.SkillsUsed = append(c.out.SkillsUsed, types.CaptureSkill{Seq: seq, Skill: skill})
}

func (c *capturer) useSkill(seq int, text string) {
	if m := skillFile.FindStringSubmatch(text); m != nil {
		c.addSkill(seq, m[1])
	}
}

func (c *capturer) addCommand(seq int, cmd string, exitCode *int, output string, timedOut bool) {
	c.out.Commands = append(c.out.Commands, types.CaptureCommand{Seq: seq, Cmd: cmd, ExitCode: exitCode, BlockedOnPrompt: BlockingPrompt(cmd, output, exitCode, timedOut) != ""})
	for _, call := range HTTPCallsInCommand(cmd, output) {
		c.out.HTTPCalls = append(c.out.HTTPCalls, types.CaptureHTTPCall{Seq: seq, Method: call.Method, URL: call.URL, Path: PathOf(call.URL), Status: call.Status})
	}
	for _, u := range ShellFetchURLs(cmd) {
		c.readPage(seq, u)
	}
	c.useSkill(seq, cmd)
}

func (c *capturer) rawToolCall(e types.Event, result *types.Event) {
	name := strings.ToLower(e.Name)
	in := AsInput(e.Input)
	var output any
	outText := ""
	if result != nil {
		output = result.Output
		outText = result.Output
	}
	seq := e.Seq
	switch {
	case SearchTools[name]:
		if !isNonSearchAction(in) {
			if opened := VisitedURLs(name, in, nil); len(opened) > 0 {
				for _, u := range opened {
					c.readPage(seq, u)
				}
			} else {
				c.out.Searches = append(c.out.Searches, types.CaptureSearch{Seq: seq, Query: SearchQuery(in), Results: SearchResults(in, output)})
			}
		} else {
			for _, u := range VisitedURLs(name, in, nil) {
				c.readPage(seq, u)
			}
		}
	case FetchTools[name] || OpenedResultTools[name]:
		for _, u := range VisitedURLs(name, in, output) {
			if IsSearchResultsPage(u) {
				q := SearchQueryOf(u)
				if q == "" {
					q = u
				}
				c.out.Searches = append(c.out.Searches, types.CaptureSearch{Seq: seq, Query: q, Results: FetchedResultsPageResults(output)})
			} else {
				c.readPage(seq, u)
			}
		}
	case ShellTools[name]:
		if cmd := ShellCommand(in); cmd != "" {
			c.addCommand(seq, cmd, exitCodeFrom(result), outText, rawTimeout.MatchString(outText))
		}
	default:
		if m := mcpTool.FindStringSubmatch(e.Name); m != nil {
			call := types.CaptureMCPCall{Seq: seq, Server: m[1], Tool: m[2], IsError: result != nil && result.IsError}
			if call.IsError {
				call.Error = result.Output
				if len(call.Error) > 500 {
					call.Error = call.Error[:500]
				}
			}
			c.out.MCPCalls = append(c.out.MCPCalls, call)
			return
		}
		if name == "skill" {
			for _, k := range []string{"skill", "name", "command"} {
				if s, ok := in[k].(string); ok {
					c.addSkill(seq, s)
					return
				}
			}
			return
		}
		if ReadTools[name] {
			for _, k := range []string{"file_path", "path", "filePath"} {
				if s, ok := in[k].(string); ok {
					c.useSkill(seq, s)
					return
				}
			}
		}
	}
}

// Capture reads what an agent did from its transcript: searches, pages, commands, MCP and HTTP calls,
// Skills, cited pages and brand mentions.
func Capture(t types.Transcript, brand types.Brand, competitors []types.Competitor) types.Capture {
	c := &capturer{out: empty()}
	typedCalls := map[string]bool{}
	results := map[string]*types.Event{}
	for i := range t.Events {
		e := &t.Events[i]
		if e.CallID != "" && typed[e.Type] {
			typedCalls[e.CallID] = true
		}
		if e.Type == "tool_result" && e.CallID != "" {
			results[e.CallID] = e
		}
	}
	for _, e := range t.Events {
		switch e.Type {
		case "web_search":
			c.out.Searches = append(c.out.Searches, types.CaptureSearch{Seq: e.Seq, Query: e.Query, Results: nonNilResults(e.Results)})
			for _, u := range VisitedURLs("web_search", input{"query": e.Query}, nil) {
				c.readPage(e.Seq, u)
			}
		case "web_fetch":
			if IsSearchResultsPage(e.URL) {
				q := SearchQueryOf(e.URL)
				if q == "" {
					q = e.URL
				}
				c.out.Searches = append(c.out.Searches, types.CaptureSearch{Seq: e.Seq, Query: q, Results: []types.SearchResult{}})
			} else {
				c.readPage(e.Seq, e.URL)
			}
		case "command":
			c.addCommand(e.Seq, e.Cmd, e.ExitCode, e.Output, e.TimedOut)
		case "mcp_call":
			c.out.MCPCalls = append(c.out.MCPCalls, types.CaptureMCPCall{Seq: e.Seq, Server: e.Server, Tool: e.Tool, IsError: e.IsError, Error: e.Error})
		case "http_call":
			c.out.HTTPCalls = append(c.out.HTTPCalls, types.CaptureHTTPCall{Seq: e.Seq, Method: strings.ToUpper(e.Method), URL: e.URL, Path: PathOf(e.URL), Status: e.Status})
		case "tool_call":
			if e.CallID != "" && typedCalls[e.CallID] {
				continue
			}
			var result *types.Event
			if e.CallID != "" {
				result = results[e.CallID]
			}
			c.rawToolCall(e, result)
		}
	}
	if text, seq, ok := FinalAnswer(t); ok {
		c.out.PagesCited = CitedPages(text, seq)
		c.out.Mentions = BrandMentions(text, seq, brand, competitors)
	}
	return c.out
}

func nonNilResults(r []types.SearchResult) []types.SearchResult {
	if r == nil {
		return []types.SearchResult{}
	}
	return r
}
