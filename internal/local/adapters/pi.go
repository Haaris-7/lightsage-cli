package adapters

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

func classifyPiTool(name string, input obj) toolKind {
	lower := strings.ToLower(name)
	if lower == "bash" || lower == "shell" {
		if cmd, ok := str(input["command"]); ok {
			return toolKind{kind: "command", cmd: UnwrapShell(cmd)}
		}
	}
	switch lower {
	case "web_search", "websearch":
		return toolKind{kind: "web_search", query: queryOf(input)}
	case "fetch_content", "webfetch", "web_fetch", "fetch":
		return toolKind{kind: "web_fetch", urls: urlsOf(input)}
	}
	if server, tool, ok := splitMCPName(name); ok {
		return toolKind{kind: "mcp", server: server, tool: tool, args: input}
	}
	return toolKind{kind: "other"}
}

// Pi reads `pi --mode json`.
var Pi types.Adapter = adapterFunc{id: "pi", new: func() types.Parser { return &piParser{pending: map[string]pendingCall{}} }}

type piParser struct {
	sink     sink
	pending  map[string]pendingCall
	usage    types.Usage
	lastText string
}

var exitedWith = regexp.MustCompile(`(?i)exited with code (\d+)`)

func (p *piParser) onMessageEnd(event obj) {
	message := recOrEmpty(event["message"])
	if message["role"] != "assistant" {
		return
	}
	b := base{}
	if t, ok := num(message["timestamp"]); ok {
		b.at = isoMillis(t)
	}
	if raw := rec(message["usage"]); raw != nil {
		u := types.Usage{InputTokens: sumOf(raw["input"], raw["cacheRead"], raw["cacheWrite"])}
		if v, ok := num(raw["output"]); ok {
			u.OutputTokens = &v
		}
		if c := rec(raw["cost"]); c != nil {
			if v, ok := num(c["total"]); ok {
				u.CostUSD = &v
			}
		}
		p.usage = addUsage(p.usage, u)
	}
	for _, raw := range list(message["content"]) {
		block := rec(raw)
		if block != nil && block["type"] == "text" {
			if text, ok := str(block["text"]); ok && strings.TrimSpace(text) != "" {
				p.lastText = text
				p.sink.emit(b.event(types.Event{Type: "message", Role: "assistant", Text: text}))
			}
		}
	}
	if stop := message["stopReason"]; stop == "error" || stop == "aborted" {
		p.sink.emit(b.event(types.Event{Type: "error", Message: strOr(message["errorMessage"], fmt.Sprintf("Pi stopped: %v", stop))}))
	}
}

func (p *piParser) Push(line string) []types.Event {
	event := parseJSONLine(line)
	if event == nil {
		return nil
	}
	switch event["type"] {
	case "message_end":
		p.onMessageEnd(event)
	case "tool_execution_start":
		callID, _ := str(event["toolCallId"])
		name := strOr(event["toolName"], "tool")
		input := recOrEmpty(event["args"])
		if callID != "" {
			p.pending[callID] = pendingCall{name: name, input: input}
		}
		p.sink.emit(types.Event{Type: "tool_call", Name: name, Input: input, CallID: callID})
	case "tool_execution_end":
		p.onToolEnd(event)
	case "error":
		message := ""
		if e := rec(event["error"]); e != nil {
			message = strOr(e["message"], strOr(e["name"], ""))
		} else {
			message = strOr(event["error"], "")
		}
		if message == "" {
			message = strOr(event["message"], "Pi failed")
		}
		p.sink.emit(types.Event{Type: "error", Message: message})
	}
	return p.sink.drain()
}

func (p *piParser) onToolEnd(event obj) {
	callID, _ := str(event["toolCallId"])
	call, ok := p.pending[callID]
	if callID == "" || !ok {
		call = pendingCall{name: strOr(event["toolName"], "tool"), input: recOrEmpty(event["args"])}
	}
	delete(p.pending, callID)
	result := recOrEmpty(event["result"])
	details := recOrEmpty(result["details"])
	content := result["content"]
	if content == nil {
		content = event["result"]
	}
	output := contentText(content)
	isError := event["isError"] == true
	kind := classifyPiTool(call.name, call.input)
	var exit *int
	if v, ok := num(details["exitCode"]); ok {
		n := int(v)
		exit = &n
	} else if m := exitedWith.FindStringSubmatch(output); m != nil {
		n, _ := strconv.Atoi(m[1])
		exit = &n
	}
	head := output
	if len(head) > 300 {
		head = head[:300]
	}
	timedOut := details["timedOut"] == true || (isError && timedOutText.MatchString(head))
	o := toolOutcome{output: output, isError: isError, timedOut: timedOut, exitCodeSet: true}
	if !timedOut {
		if exit != nil {
			o.exitCode = exit
		} else if isError {
			o.exitCode = types.IntPtr(1)
		} else {
			o.exitCode = types.IntPtr(0)
		}
	}
	if kind.kind == "web_search" {
		source := details["results"]
		if source == nil {
			source = details["sources"]
		}
		if found := SearchResults(source); len(found) > 0 {
			o.results = found
		}
	}
	emitToolOutcome(&p.sink, kind, o, base{callID: callID})
}

func (p *piParser) End() []types.Event {
	p.sink.emit(types.Event{Type: "final", Text: p.lastText, Usage: usagePtr(p.usage)})
	return p.sink.drain()
}
