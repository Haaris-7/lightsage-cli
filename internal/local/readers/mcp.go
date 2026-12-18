package readers

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/proc"
	"github.com/lightsagehq/lightsage-cli/internal/local/redact"
)

const (
	MCPProtocolVersion = "2025-06-18"
	maxToolPages       = 20
)

var clientInfo = map[string]string{"name": "lightsage-cli", "version": "0"}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcMessage struct {
	ID     json.RawMessage `json:"id,omitempty"`
	Method string          `json:"method,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *rpcError       `json:"error,omitempty"`
}

type request func(method string, params any) (json.RawMessage, error)

// orderedKeys lists an object's keys in the order they're written.
func orderedKeys(raw json.RawMessage) []string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil
	}
	keys := []string{}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return keys
		}
		key, _ := t.(string)
		keys = append(keys, key)
		var skip json.RawMessage
		if dec.Decode(&skip) != nil {
			return keys
		}
	}
	return keys
}

func toolInfo(raw json.RawMessage) (MCPToolInfo, bool) {
	var tool struct {
		Name        *string `json:"name"`
		Description any     `json:"description"`
		InputSchema struct {
			Properties json.RawMessage `json:"properties"`
			Required   []any           `json:"required"`
		} `json:"inputSchema"`
	}
	if json.Unmarshal(raw, &tool) != nil || tool.Name == nil {
		return MCPToolInfo{}, false
	}
	desc, _ := tool.Description.(string)
	info := MCPToolInfo{Name: *tool.Name, Description: strings.TrimSpace(desc), Params: orderedKeys(tool.InputSchema.Properties), Required: []string{}}
	if info.Params == nil {
		info.Params = []string{}
	}
	for _, r := range tool.InputSchema.Required {
		info.Required = append(info.Required, fmt.Sprint(r))
	}
	return info, true
}

func listTools(req request, source, transport string) (MCPReadout, error) {
	initRaw, err := req("initialize", map[string]any{"protocolVersion": MCPProtocolVersion, "capabilities": map[string]any{}, "clientInfo": clientInfo})
	if err != nil {
		return MCPReadout{}, err
	}
	tools := []MCPToolInfo{}
	cursors := map[string]bool{}
	cursor := ""
	for page := 0; page < maxToolPages; page++ {
		params := map[string]any{}
		if cursor != "" {
			params["cursor"] = cursor
		}
		raw, err := req("tools/list", params)
		if err != nil {
			return MCPReadout{}, err
		}
		var result struct {
			Tools      []json.RawMessage `json:"tools"`
			NextCursor any               `json:"nextCursor"`
		}
		_ = json.Unmarshal(raw, &result)
		for _, t := range result.Tools {
			if info, ok := toolInfo(t); ok {
				tools = append(tools, info)
			}
		}
		cursor, _ = result.NextCursor.(string)
		if cursor == "" {
			break
		}
		if cursors[cursor] {
			return MCPReadout{}, &readError{"tools/list repeated a pagination cursor"}
		}
		cursors[cursor] = true
	}
	var init struct {
		ServerInfo struct {
			Name    any `json:"name"`
			Version any `json:"version"`
		} `json:"serverInfo"`
		Instructions any `json:"instructions"`
	}
	_ = json.Unmarshal(initRaw, &init)
	out := MCPReadout{Source: source, Transport: transport, Tools: tools}
	out.ServerName, _ = init.ServerInfo.Name.(string)
	out.ServerVersion, _ = init.ServerInfo.Version.(string)
	instructions, _ := init.Instructions.(string)
	out.Instructions = strings.TrimSpace(instructions)
	return out, nil
}

func unwrap(m rpcMessage, method string) (json.RawMessage, error) {
	if m.Error != nil {
		msg := m.Error.Message
		if msg == "" {
			b, _ := json.Marshal(m.Error)
			msg = string(b)
		}
		return nil, &readError{fmt.Sprintf("%s failed: %s", method, msg)}
	}
	if len(m.Result) == 0 || m.Result[0] != '{' {
		return json.RawMessage("{}"), nil
	}
	return m.Result, nil
}

type StdioMCPOptions struct {
	// EnvNames are env vars passed to the server from Getenv. Nothing else from the host env is passed but PATH and HOME.
	EnvNames []string
	Getenv   func(string) (string, bool)
	Dir      string
	Timeout  time.Duration
}

// ListStdioMCPTools starts a stdio MCP server, runs initialize and tools/list over newline-delimited JSON-RPC, then stops it.
func ListStdioMCPTools(ctx context.Context, argv []string, source string, o StdioMCPOptions) (MCPReadout, error) {
	if o.Getenv == nil {
		o.Getenv = os.LookupEnv
	}
	if o.Timeout == 0 {
		o.Timeout = 60 * time.Second
	}
	if source == "" {
		source = strings.Join(argv, " ")
	}
	if len(argv) == 0 {
		return MCPReadout{}, &readError{"No MCP server command given"}
	}
	passed := map[string]string{}
	secrets := []string{}
	for _, name := range o.EnvNames {
		if v, ok := o.Getenv(name); ok {
			passed[name] = v
			secrets = append(secrets, v)
		}
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = o.Dir
	cmd.Env = EnvList(CleanEnv(o.Getenv, passed))
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	var stderrMu sync.Mutex
	var stderrTail []byte
	cmd.Stderr = writerFunc(func(p []byte) {
		stderrMu.Lock()
		stderrTail = append(stderrTail, p...)
		if len(stderrTail) > 2000 {
			stderrTail = stderrTail[len(stderrTail)-2000:]
		}
		stderrMu.Unlock()
	})
	if err := proc.StartGroup(cmd); err != nil {
		return MCPReadout{}, &readError{fmt.Sprintf("Couldn't start %s: %s", argv[0], err)}
	}
	exited := make(chan struct{})
	var exitErr error
	go func() {
		exitErr = cmd.Wait()
		close(exited)
	}()
	defer func() {
		_ = stdin.Close()
		proc.TermGroup(cmd)
		select {
		case <-exited:
		case <-time.After(2 * time.Second):
		}
		proc.KillGroup(cmd)
	}()

	var writeMu sync.Mutex
	send := func(message any) {
		b, _ := json.Marshal(message)
		writeMu.Lock()
		_, _ = stdin.Write(append(b, '\n'))
		writeMu.Unlock()
	}
	responses := make(chan rpcMessage, 16)
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Buffer(make([]byte, 64*1024), 16<<20)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if !strings.HasPrefix(line, "{") {
				continue
			}
			var m rpcMessage
			if json.Unmarshal([]byte(line), &m) != nil {
				continue
			}
			hasID := len(m.ID) > 0 && string(m.ID) != "null"
			if m.Method != "" && hasID {
				switch m.Method {
				case "ping":
					send(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": map[string]any{}})
				case "roots/list":
					send(map[string]any{"jsonrpc": "2.0", "id": m.ID, "result": map[string]any{"roots": []any{}}})
				default:
					send(map[string]any{"jsonrpc": "2.0", "id": m.ID, "error": map[string]any{"code": -32601, "message": "Method not found"}})
				}
				continue
			}
			if hasID {
				responses <- m
			}
		}
	}()

	deadline := time.NewTimer(o.Timeout)
	defer deadline.Stop()
	timeoutErr := &readError{fmt.Sprintf("MCP server didn't list its tools within %ds", int(o.Timeout.Round(time.Second)/time.Second))}
	nextID := 1
	req := func(method string, params any) (json.RawMessage, error) {
		id := nextID
		nextID++
		send(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		for {
			select {
			case m := <-responses:
				if string(m.ID) != fmt.Sprint(id) {
					continue
				}
				if method == "initialize" {
					send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
				}
				return unwrap(m, method)
			case <-exited:
				select {
				case m := <-responses:
					if string(m.ID) == fmt.Sprint(id) {
						return unwrap(m, method)
					}
				default:
				}
				stderrMu.Lock()
				tail := redact.String(strings.TrimSpace(string(stderrTail)), secrets)
				stderrMu.Unlock()
				how := "code 0"
				var ee *exec.ExitError
				if errors.As(exitErr, &ee) {
					how = fmt.Sprintf("code %d", ee.ExitCode())
					if ee.ExitCode() < 0 {
						how = "killed"
					}
				}
				if tail != "" {
					tail = ": " + tail
				}
				return nil, &readError{fmt.Sprintf("MCP server exited (%s) before answering%s", how, tail)}
			case <-deadline.C:
				return nil, timeoutErr
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	return listTools(req, source, "stdio")
}

type writerFunc func([]byte)

func (f writerFunc) Write(p []byte) (int, error) {
	f(p)
	return len(p), nil
}

type SSEEvent struct {
	Event string
	Data  string
}

var (
	sseBlock = regexp.MustCompile(`\r?\n\r?\n`)
	sseLine  = regexp.MustCompile(`\r?\n`)
)

func ParseSSE(text string) []SSEEvent {
	events := []SSEEvent{}
	for _, block := range sseBlock.Split(text, -1) {
		event := "message"
		var data []string
		for _, line := range sseLine.Split(block, -1) {
			if strings.HasPrefix(line, "event:") {
				event = strings.TrimSpace(line[6:])
			} else if strings.HasPrefix(line, "data:") {
				data = append(data, strings.TrimPrefix(line[5:], " "))
			}
		}
		if len(data) > 0 {
			events = append(events, SSEEvent{event, strings.Join(data, "\n")})
		}
	}
	return events
}

type RemoteMCPOptions struct {
	// TokenEnv names the env var holding a bearer token. The value is never printed.
	TokenEnv string
	Getenv   func(string) (string, bool)
	HTTP     *http.Client
	Timeout  time.Duration
}

// ListRemoteMCPTools lists a remote MCP server's tools over streamable HTTP, reading JSON or SSE responses.
func ListRemoteMCPTools(ctx context.Context, url string, o RemoteMCPOptions) (MCPReadout, error) {
	if o.Getenv == nil {
		o.Getenv = os.LookupEnv
	}
	if o.HTTP == nil {
		o.HTTP = http.DefaultClient
	}
	if o.Timeout == 0 {
		o.Timeout = 30 * time.Second
	}
	token := ""
	if o.TokenEnv != "" {
		token, _ = o.Getenv(o.TokenEnv)
		if token == "" {
			return MCPReadout{}, &readError{fmt.Sprintf("%s isn't set, so there's no token for %s", o.TokenEnv, url)}
		}
	}
	secrets := []string{token}
	ctx, cancel := context.WithTimeout(ctx, o.Timeout)
	defer cancel()
	sessionID := ""
	nextID := 1

	post := func(body any) (*http.Response, []byte, error) {
		b, _ := json.Marshal(body)
		r, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
		if err != nil {
			return nil, nil, &readError{redact.String(fmt.Sprintf("Couldn't reach %s: %s", url, err), secrets)}
		}
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept", "application/json, text/event-stream")
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if sessionID != "" {
			r.Header.Set("Mcp-Session-Id", sessionID)
			r.Header.Set("MCP-Protocol-Version", MCPProtocolVersion)
		}
		resp, err := o.HTTP.Do(r)
		if err != nil {
			reason := err.Error()
			if ctx.Err() != nil {
				reason = fmt.Sprintf("no answer within %ds", int(o.Timeout.Round(time.Second)/time.Second))
			}
			return nil, nil, &readError{redact.String(fmt.Sprintf("Couldn't reach %s: %s", url, reason), secrets)}
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		if id := resp.Header.Get("Mcp-Session-Id"); id != "" {
			sessionID = id
		}
		return resp, data, nil
	}

	req := func(method string, params any) (json.RawMessage, error) {
		id := nextID
		nextID++
		resp, text, err := post(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			hint := "It needs a token: pass one with an env var name"
			if o.TokenEnv != "" {
				hint = "Check the token in " + o.TokenEnv
			}
			return nil, &readError{fmt.Sprintf("%s rejected the request (HTTP %d). %s", url, resp.StatusCode, hint)}
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return nil, &readError{redact.String(fmt.Sprintf("%s returned HTTP %d: %s", method, resp.StatusCode, head(string(text), 300)), secrets)}
		}
		var raws []json.RawMessage
		if strings.Contains(resp.Header.Get("Content-Type"), "text/event-stream") {
			for _, e := range ParseSSE(string(text)) {
				raws = append(raws, flatten(json.RawMessage(e.Data))...)
			}
		} else {
			raws = flatten(text)
		}
		for _, raw := range raws {
			var m rpcMessage
			if json.Unmarshal(raw, &m) == nil && string(m.ID) == fmt.Sprint(id) {
				if method == "initialize" {
					if _, _, err := post(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
						return nil, err
					}
				}
				return unwrap(m, method)
			}
		}
		return nil, &readError{fmt.Sprintf("%s: no JSON-RPC response with id %d", method, id)}
	}
	return listTools(req, url, "http")
}

func flatten(raw []byte) []json.RawMessage {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		return list
	}
	if json.Valid(raw) {
		return []json.RawMessage{raw}
	}
	return nil
}
