package readers

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"testing"
)

const helperMarker = "lightsage-mcp-helper"

// mcpServerArgv runs this test binary as a fake stdio MCP server in the given mode.
func mcpServerArgv(mode string) []string {
	return []string{os.Args[0], "-test.run=^TestMCPServerHelper$", "--", helperMarker, mode}
}

func TestMCPServerHelper(t *testing.T) {
	mode := ""
	for i, a := range os.Args {
		if a == helperMarker && i+1 < len(os.Args) {
			mode = os.Args[i+1]
		}
	}
	if mode == "" {
		return
	}
	if mode == "crash" {
		key := os.Getenv("PAYLANE_KEY")
		if key == "" {
			key = "no key"
		}
		fmt.Fprintf(os.Stderr, "boom with %s\n", key)
		os.Exit(2)
	}
	tools := []any{
		map[string]any{"name": "create_refund", "description": "Refund a payment", "inputSchema": json.RawMessage(`{"type":"object","properties":{"payment":{"type":"string"},"amount":{"type":"integer"}},"required":["payment"]}`)},
		map[string]any{"name": "list_customers", "description": "List customers", "inputSchema": json.RawMessage(`{"type":"object","properties":{"limit":{"type":"integer"}}}`)},
	}
	send := func(m any) {
		b, _ := json.Marshal(m)
		fmt.Println(string(b))
	}
	fmt.Println("server starting")
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		var m struct {
			ID     *int `json:"id"`
			Method string
			Params struct {
				ProtocolVersion string `json:"protocolVersion"`
				Cursor          string `json:"cursor"`
			}
		}
		if json.Unmarshal(scanner.Bytes(), &m) != nil || mode == "hang" || m.ID == nil {
			continue
		}
		switch m.Method {
		case "initialize":
			yes := func(k string) string {
				if os.Getenv(k) != "" {
					return "yes"
				}
				return "no"
			}
			send(map[string]any{"jsonrpc": "2.0", "method": "notifications/message", "params": map[string]any{"level": "info", "data": "hi"}})
			send(map[string]any{"jsonrpc": "2.0", "id": *m.ID, "result": map[string]any{
				"protocolVersion": m.Params.ProtocolVersion, "capabilities": map[string]any{"tools": map[string]any{}},
				"serverInfo":   map[string]any{"name": "paylane-mcp", "version": "1.2.0"},
				"instructions": fmt.Sprintf("Key set: %s; home leaked: %s", yes("PAYLANE_KEY"), yes("SECRET_FROM_HOST")),
			}})
		case "tools/list":
			result := map[string]any{"tools": []any{tools[0]}, "nextCursor": "page-2"}
			if m.Params.Cursor == "page-2" {
				result = map[string]any{"tools": []any{tools[1]}}
			}
			send(map[string]any{"jsonrpc": "2.0", "id": *m.ID, "result": result})
		default:
			send(map[string]any{"jsonrpc": "2.0", "id": *m.ID, "error": map[string]any{"code": -32601, "message": "Method not found"}})
		}
	}
	os.Exit(0)
}
