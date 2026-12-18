package adapters

import (
	"regexp"
	"sort"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

var openCodeBuiltins = map[string]bool{}

func init() {
	for _, name := range strings.Fields("bash read write edit multiedit patch apply_patch glob grep list ls webfetch websearch codesearch todowrite todoread task skill question execute invalid lsp_diagnostics lsp_hover") {
		openCodeBuiltins[name] = true
	}
}

var nonServerChars = regexp.MustCompile(`[^A-Za-z0-9_-]`)

func classifyOpenCodeTool(name string, input obj, mcpServers []string) toolKind {
	lower := strings.ToLower(name)
	if lower == "bash" || lower == "shell" {
		if cmd, ok := str(input["command"]); ok {
			return toolKind{kind: "command", cmd: UnwrapShell(cmd)}
		}
	}
	if lower == "websearch" || lower == "web_search" {
		return toolKind{kind: "web_search", query: queryOf(input)}
	}
	if lower == "webfetch" || lower == "web_fetch" {
		return toolKind{kind: "web_fetch", urls: urlsOf(input)}
	}
	names := make([]string, len(mcpServers))
	for i, s := range mcpServers {
		names[i] = nonServerChars.ReplaceAllString(s, "_")
	}
	sort.SliceStable(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	for _, server := range names {
		if strings.HasPrefix(name, server+"_") {
			return toolKind{kind: "mcp", server: server, tool: name[len(server)+1:], args: input}
		}
	}
	if !openCodeBuiltins[lower] && strings.Contains(name, "_") && len(mcpServers) == 0 {
		server, tool, _ := strings.Cut(name, "_")
		return toolKind{kind: "mcp", server: server, tool: tool, args: input}
	}
	return toolKind{kind: "other"}
}

// NewOpenCode reads `opencode run --format json`, and the server's message.part.updated events.
// mcpServers are the run's MCP server names; OpenCode names their tools `<server>_<tool>`.
func NewOpenCode(mcpServers []string) types.Adapter {
	return adapterFunc{id: "opencode", new: func() types.Parser { return &openCodeParser{done: map[string]bool{}, mcpServers: mcpServers} }}
}

type openCodeParser struct {
	sink       sink
	done       map[string]bool
	usage      types.Usage
	lastText   string
	mcpServers []string
}

func openCodeError(err any) string {
	if e := rec(err); e != nil {
		data := recOrEmpty(e["data"])
		for _, v := range []any{e["message"], data["message"], e["name"]} {
			if s, ok := str(v); ok {
				return s
			}
		}
		return "OpenCode failed"
	}
	return strOr(err, "OpenCode failed")
}

var timedOutText = regexp.MustCompile(`(?i)timed out`)

func (p *openCodeParser) onText(part obj, b base, requireEnd bool) {
	text := strOr(part["text"], "")
	if strings.TrimSpace(text) == "" || part["synthetic"] == true {
		return
	}
	if requireEnd {
		t := rec(part["time"])
		if t == nil || t["end"] == nil || t["end"] == false || t["end"] == 0.0 {
			return
		}
	}
	if id, ok := str(part["id"]); ok {
		if p.done[id] {
			return
		}
		p.done[id] = true
	}
	p.lastText = text
	p.sink.emit(b.event(types.Event{Type: "message", Role: "assistant", Text: text}))
}

func (p *openCodeParser) onTool(part obj, b base) {
	state := recOrEmpty(part["state"])
	status := strOr(state["status"], "")
	if status != "completed" && status != "error" {
		return
	}
	callID, ok := str(part["callID"])
	if !ok {
		callID, _ = str(part["id"])
	}
	if callID != "" {
		if p.done[callID] {
			return
		}
		p.done[callID] = true
	}
	name := strOr(part["tool"], "tool")
	if name == "todowrite" || name == "todoread" {
		return
	}
	input := recOrEmpty(state["input"])
	b.callID = callID
	p.sink.emit(b.event(types.Event{Type: "tool_call", Name: name, Input: input}))
	metadata := recOrEmpty(state["metadata"])
	isError := status == "error"
	var output string
	if isError {
		output = openCodeError(state["error"])
	} else {
		out := state["output"]
		if out == nil {
			out = metadata["output"]
		}
		output = stringify(out)
	}
	o := toolOutcome{output: output, isError: isError}
	exit, hasExit := num(metadata["exit"])
	if !hasExit {
		exit, hasExit = num(metadata["exitCode"])
	}
	if hasExit {
		n := int(exit)
		o.exitCode = &n
		o.exitCodeSet = true
		o.isError = isError || n != 0
	}
	head := output
	if len(head) > 200 {
		head = head[:200]
	}
	o.timedOut = metadata["timedOut"] == true || (isError && timedOutText.MatchString(head))
	emitToolOutcome(&p.sink, classifyOpenCodeTool(name, input, p.mcpServers), o, b)
}

func (p *openCodeParser) onPart(part obj, b base, fromServer bool) {
	switch part["type"] {
	case "text":
		p.onText(part, b, fromServer)
	case "tool":
		p.onTool(part, b)
	case "step-finish":
		tokens := recOrEmpty(part["tokens"])
		cache := recOrEmpty(tokens["cache"])
		u := types.Usage{InputTokens: sumOf(tokens["input"], cache["read"], cache["write"]), OutputTokens: sumOf(tokens["output"], tokens["reasoning"])}
		if v, ok := num(part["cost"]); ok {
			u.CostUSD = &v
		}
		p.usage = addUsage(p.usage, u)
	}
}

func (p *openCodeParser) Push(line string) []types.Event {
	event := parseJSONLine(line)
	if event == nil {
		return nil
	}
	b := base{}
	if t, ok := num(event["timestamp"]); ok {
		b.at = isoMillis(t)
	}
	part := rec(event["part"])
	switch event["type"] {
	case "text", "tool_use", "step_finish":
		if part != nil {
			p.onPart(part, b, false)
		}
	case "message.part.updated":
		if inner := rec(recOrEmpty(event["properties"])["part"]); inner != nil {
			p.onPart(inner, b, true)
		}
	case "error", "session.error":
		err := event["error"]
		if err == nil {
			err = recOrEmpty(event["properties"])["error"]
		}
		p.sink.emit(b.event(types.Event{Type: "error", Message: openCodeError(err)}))
	}
	return p.sink.drain()
}

func (p *openCodeParser) End() []types.Event {
	p.sink.emit(types.Event{Type: "final", Text: p.lastText, Usage: usagePtr(p.usage)})
	return p.sink.drain()
}
