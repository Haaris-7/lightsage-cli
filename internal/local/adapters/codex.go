package adapters

import (
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

var pageActions = map[string]bool{"open_page": true, "openPage": true, "find_in_page": true, "findInPage": true}

type codexCall struct {
	name  string
	input any
	kind  toolKind
}

func codexToolCall(item obj) *codexCall {
	switch item["type"] {
	case "command_execution":
		cmd := UnwrapShell(strOr(item["command"], ""))
		return &codexCall{name: "shell", input: obj{"command": cmd}, kind: toolKind{kind: "command", cmd: cmd}}
	case "mcp_tool_call":
		server := strOr(item["server"], "")
		tool := strOr(item["tool"], "")
		args := item["arguments"]
		if args == nil {
			args = obj{}
		}
		return &codexCall{name: "mcp__" + server + "__" + tool, input: args, kind: toolKind{kind: "mcp", server: server, tool: tool, args: args}}
	case "web_search":
		action := recOrEmpty(item["action"])
		if pageActions[strOr(action["type"], "")] {
			if urls := codexPageURLs(item, action); len(urls) > 0 {
				return &codexCall{name: "web_fetch", input: obj{"url": urls[0], "action": action}, kind: toolKind{kind: "web_fetch", urls: urls}}
			}
		}
		merged := obj{}
		for k, v := range action {
			merged[k] = v
		}
		if q, ok := str(item["query"]); ok {
			merged["query"] = q
		} else if q, ok := str(action["query"]); ok {
			merged["query"] = q
		} else {
			delete(merged, "query")
		}
		query := queryOf(merged)
		return &codexCall{name: "web_search", input: obj{"query": query, "action": action}, kind: toolKind{kind: "web_search", query: query}}
	case "file_change":
		return &codexCall{name: "file_change", input: obj{"changes": item["changes"]}, kind: toolKind{kind: "other"}}
	}
	return nil
}

// codexPageURLs lists the pages an open_page or find_in_page call read. One call can open several pages:
// action.url names only the first, and results list each page with a ref_id such as "turn0view1".
// Only entries labelled "view" count, so a listed page that wasn't opened isn't taken as read.
// The first URL is the one the action names (or the first viewed page when it names none).
func codexPageURLs(item, action obj) []string {
	urls := []string{}
	seen := map[string]bool{}
	add := func(u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			urls = append(urls, u)
		}
	}
	add(strOr(action["url"], ""))
	if results, ok := item["results"].([]any); ok {
		for _, r := range results {
			if m := rec(r); m != nil && strOr(m["type"], "") == "text_result" && strings.Contains(strOr(m["ref_id"], ""), "view") {
				add(strOr(m["url"], ""))
			}
		}
	}
	return urls
}

func codexOutcome(item obj) toolOutcome {
	status := strOr(item["status"], "")
	failed := status == "failed" || status == "declined"
	switch item["type"] {
	case "command_execution":
		o := toolOutcome{output: strOr(item["aggregated_output"], ""), exitCodeSet: true}
		if code, ok := num(item["exit_code"]); ok {
			n := int(code)
			o.exitCode = &n
			o.isError = failed || n != 0
		} else {
			o.isError = failed
			if failed {
				o.exitCode = types.IntPtr(1)
			}
		}
		return o
	case "mcp_tool_call":
		errText := ""
		if e := rec(item["error"]); e != nil {
			errText = strOr(e["message"], "")
		} else {
			errText = strOr(item["error"], "")
		}
		result := recOrEmpty(item["result"])
		text := contentText(result["content"])
		structured, ok := result["structured_content"]
		if !ok || structured == nil {
			structured = result["structuredContent"]
		}
		output := errText
		if output == "" {
			parts := []string{}
			if text != "" {
				parts = append(parts, text)
			}
			if structured != nil {
				if s := stringify(structured); s != "" {
					parts = append(parts, s)
				}
			}
			output = strings.Join(parts, "\n")
		}
		return toolOutcome{output: output, isError: failed || errText != "" || result["isError"] == true, err: errText}
	case "web_search":
		source := item["results"]
		if source == nil {
			source = item["sources"]
		}
		if source == nil {
			source = recOrEmpty(item["action"])["sources"]
		}
		results := SearchResults(source)
		urls := make([]string, len(results))
		for i, r := range results {
			urls[i] = r.URL
		}
		return toolOutcome{output: strings.Join(urls, "\n"), isError: failed, results: results}
	}
	out := item["changes"]
	if out == nil {
		out = item["output"]
	}
	return toolOutcome{output: stringify(out), isError: failed}
}

// Codex reads `codex exec --json`.
var Codex types.Adapter = adapterFunc{id: "codex", new: func() types.Parser { return &codexParser{started: map[string]bool{}, read: map[string]bool{}} }}

type codexParser struct {
	sink     sink
	started  map[string]bool
	read     map[string]bool
	usage    types.Usage
	lastText string
	finished bool
}

func (p *codexParser) onItem(item obj, completed bool) {
	id, _ := str(item["id"])
	if call := codexToolCall(item); call != nil {
		if id == "" || !p.started[id] {
			if id != "" {
				p.started[id] = true
			}
			p.sink.emit(types.Event{Type: "tool_call", Name: call.name, Input: call.input, CallID: id})
		}
		if completed {
			if call.kind.kind == "web_fetch" {
				call.kind.urls = p.newPages(call.kind.urls)
			}
			emitToolOutcome(&p.sink, call.kind, codexOutcome(item), base{callID: id})
		}
		return
	}
	if !completed {
		return
	}
	switch item["type"] {
	case "agent_message":
		text := strOr(item["text"], "")
		if strings.TrimSpace(text) != "" {
			p.lastText = text
			p.sink.emit(types.Event{Type: "message", Role: "assistant", Text: text})
		}
	}
}

// newPages keeps the page the action names and drops other listed pages already read this run:
// Codex lists the same pages again on later actions, which would count one read many times.
func (p *codexParser) newPages(urls []string) []string {
	out := []string{}
	for i, u := range urls {
		if i == 0 || !p.read[u] {
			out = append(out, u)
		}
		p.read[u] = true
	}
	return out
}

func (p *codexParser) Push(line string) []types.Event {
	event := parseJSONLine(line)
	if event == nil {
		return nil
	}
	item := rec(event["item"])
	switch event["type"] {
	case "item.started":
		if item != nil {
			p.onItem(item, false)
		}
	case "item.completed":
		if item != nil {
			p.onItem(item, true)
		}
	case "turn.completed":
		raw := recOrEmpty(event["usage"])
		turn := types.Usage{}
		if v, ok := num(raw["input_tokens"]); ok {
			turn.InputTokens = &v
		}
		if v, ok := num(raw["output_tokens"]); ok {
			turn.OutputTokens = &v
		}
		p.usage = addUsage(p.usage, turn)
		p.finished = true
		p.sink.emit(types.Event{Type: "final", Text: p.lastText, Usage: usagePtr(p.usage)})
	case "turn.failed", "error":
		message := ""
		if e := rec(event["error"]); e != nil {
			message = strOr(e["message"], "")
		} else {
			message = strOr(event["error"], "")
		}
		if message == "" {
			message = strOr(event["message"], "Codex failed")
		}
		p.sink.emit(types.Event{Type: "error", Message: message})
	}
	return p.sink.drain()
}

func (p *codexParser) End() []types.Event {
	if !p.finished {
		p.sink.emit(types.Event{Type: "final", Text: p.lastText, Usage: usagePtr(p.usage)})
	}
	return p.sink.drain()
}
