package adapters

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type pendingCall struct {
	name  string
	input obj
}

func classifyClaudeTool(name string, input obj) toolKind {
	if name == "Bash" || name == "BashOutput" {
		if cmd, ok := str(input["command"]); ok {
			return toolKind{kind: "command", cmd: cmd}
		}
	}
	switch name {
	case "WebSearch":
		return toolKind{kind: "web_search", query: queryOf(input)}
	case "WebFetch":
		return toolKind{kind: "web_fetch", urls: urlsOf(input)}
	}
	if server, tool, ok := splitMCPName(name); ok {
		return toolKind{kind: "mcp", server: server, tool: tool, args: input}
	}
	return toolKind{kind: "other"}
}

type adapterFunc struct {
	id  string
	new func() types.Parser
}

func (a adapterFunc) ID() string              { return a.id }
func (a adapterFunc) NewParser() types.Parser { return a.new() }

// ClaudeCode reads `claude -p --output-format stream-json --verbose`.
var ClaudeCode types.Adapter = adapterFunc{id: "claude-code", new: func() types.Parser { return &claudeParser{pending: map[string]pendingCall{}} }}

type claudeParser struct {
	sink     sink
	pending  map[string]pendingCall
	lastText string
	finished bool
}

var (
	exitCodeLine    = regexp.MustCompile(`^Exit code (\d+)`)
	commandTimedOut = regexp.MustCompile(`(?i)^Command timed out`)
)

func (p *claudeParser) onAssistant(event obj) {
	message := recOrEmpty(event["message"])
	for _, raw := range list(message["content"]) {
		block := rec(raw)
		if block == nil {
			continue
		}
		switch block["type"] {
		case "text":
			if text, ok := str(block["text"]); ok && strings.TrimSpace(text) != "" {
				p.lastText = text
				p.sink.emit(types.Event{Type: "message", Role: "assistant", Text: text})
			}
		case "tool_use":
			name := strOr(block["name"], "tool")
			input := recOrEmpty(block["input"])
			callID, _ := str(block["id"])
			if callID != "" {
				p.pending[callID] = pendingCall{name: name, input: input}
			}
			p.sink.emit(types.Event{Type: "tool_call", Name: name, Input: input, CallID: callID})
		}
	}
}

func (p *claudeParser) onUser(event obj) {
	message := recOrEmpty(event["message"])
	extra := recOrEmpty(event["tool_use_result"])
	for _, raw := range list(message["content"]) {
		block := rec(raw)
		if block == nil || block["type"] != "tool_result" {
			continue
		}
		callID, _ := str(block["tool_use_id"])
		call, found := p.pending[callID]
		delete(p.pending, callID)
		output := contentText(block["content"])
		isError := block["is_error"] == true
		kind := toolKind{kind: "other"}
		if found {
			kind = classifyClaudeTool(call.name, call.input)
		}
		timedOut := extra["interrupted"] == true || commandTimedOut.MatchString(output)
		var exit *int
		if !timedOut {
			if m := exitCodeLine.FindStringSubmatch(output); m != nil {
				n, _ := strconv.Atoi(m[1])
				exit = &n
			} else if isError {
				exit = types.IntPtr(1)
			} else {
				exit = types.IntPtr(0)
			}
		}
		emitToolOutcome(&p.sink, kind, toolOutcome{output: output, isError: isError, exitCode: exit, exitCodeSet: true, timedOut: timedOut}, base{callID: callID})
	}
}

func (p *claudeParser) onResult(event obj) {
	p.finished = true
	usageIn := recOrEmpty(event["usage"])
	usage := types.Usage{InputTokens: sumOf(usageIn["input_tokens"], usageIn["cache_read_input_tokens"], usageIn["cache_creation_input_tokens"])}
	if v, ok := num(usageIn["output_tokens"]); ok {
		usage.OutputTokens = &v
	}
	if v, ok := num(event["total_cost_usd"]); ok {
		usage.CostUSD = &v
	}
	subtype, hasSubtype := str(event["subtype"])
	failed := event["is_error"] == true || (hasSubtype && subtype != "success")
	text := strOr(event["result"], "")
	if failed {
		errs := []string{}
		for _, e := range list(event["errors"]) {
			errs = append(errs, fmt.Sprint(e))
		}
		message := strings.Join(errs, "; ")
		if message == "" {
			message = text
		}
		if message == "" {
			if !hasSubtype {
				subtype = "error"
			}
			message = "Claude Code stopped: " + subtype
		}
		p.sink.emit(types.Event{Type: "error", Message: message})
	}
	final := text
	if failed || final == "" {
		final = p.lastText
	}
	p.sink.emit(types.Event{Type: "final", Text: final, Usage: usagePtr(usage)})
}

func (p *claudeParser) onSystem(event obj) {
	servers, ok := event["mcp_servers"].([]any)
	if event["subtype"] != "init" || !ok {
		return
	}
	for _, raw := range servers {
		if s := rec(raw); s != nil && s["status"] == "failed" {
			p.sink.emit(types.Event{Type: "error", Message: fmt.Sprintf("MCP server %s failed to connect", strOr(s["name"], "?"))})
		}
	}
}

func (p *claudeParser) Push(line string) []types.Event {
	event := parseJSONLine(line)
	if event == nil {
		return nil
	}
	switch event["type"] {
	case "assistant":
		p.onAssistant(event)
	case "user":
		p.onUser(event)
	case "result":
		p.onResult(event)
	case "system":
		p.onSystem(event)
	}
	return p.sink.drain()
}

func (p *claudeParser) End() []types.Event {
	if !p.finished {
		p.sink.emit(types.Event{Type: "final", Text: p.lastText})
	}
	return p.sink.drain()
}
