package draft

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/readers"
	"github.com/lightsagehq/lightsage-cli/internal/local/store"
)

const UnreviewedMark = "# lightsage: unreviewed"

var ApprovalsFile = filepath.Join(".lightsage", "approved-commands.json")

// HostCommand is a command lightsage.yaml would have lightsage run on this machine.
type HostCommand struct {
	Kind string `json:"kind"`
	// Command is what runs: `<bin> --help` and its subcommands' help, or the MCP server command.
	Command string `json:"command"`
}

// MarkUnreviewed marks a config an agent wrote as unreviewed, so its commands are always asked about.
func MarkUnreviewed(text, agent string) string {
	if IsUnreviewed(text) {
		return text
	}
	return UnreviewedMark + " (written by " + agent + "). Review it: lightsage asks before running its commands on this machine.\n" + text
}

func IsUnreviewed(text string) bool {
	first, _, _ := strings.Cut(text, "\n")
	return strings.HasPrefix(first, UnreviewedMark)
}

func MarkReviewed(text string) string {
	if !IsUnreviewed(text) {
		return text
	}
	_, rest, _ := strings.Cut(text, "\n")
	return rest
}

// HostCommands lists the commands these config-derived inputs would run on this machine.
func HostCommands(in readers.ProductInputs) []HostCommand {
	out := []HostCommand{}
	for _, bin := range in.CLI {
		out = append(out, HostCommand{"cli", bin + " --help"})
	}
	for _, t := range in.MCP {
		if t.Command != "" && t.URL == "" {
			out = append(out, HostCommand{"mcp", t.Command})
		}
	}
	return out
}

// WithoutHostCommands drops every input that runs on this machine.
func WithoutHostCommands(in readers.ProductInputs) readers.ProductInputs {
	mcp := []readers.MCPTarget{}
	for _, t := range in.MCP {
		if t.URL != "" {
			mcp = append(mcp, t)
		}
	}
	in.CLI = []string{}
	in.MCP = mcp
	return in
}

func approvalKey(configPath string, c HostCommand) string {
	abs, _ := filepath.Abs(configPath)
	data, _ := json.Marshal([]string{abs, c.Kind, c.Command})
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func readApprovals(cwd string) []string {
	data, err := os.ReadFile(filepath.Join(cwd, ApprovalsFile))
	if err != nil {
		return nil
	}
	var list []any
	if json.Unmarshal(data, &list) != nil {
		return nil
	}
	out := []string{}
	for _, v := range list {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// UnapprovedCommands lists the commands the user hasn't approved for this config yet; all of them while the config is unreviewed.
func UnapprovedCommands(cwd, configPath string, commands []HostCommand, configText string) []HostCommand {
	if IsUnreviewed(configText) {
		return commands
	}
	approved := map[string]bool{}
	for _, k := range readApprovals(cwd) {
		approved[k] = true
	}
	out := []HostCommand{}
	for _, c := range commands {
		if !approved[approvalKey(configPath, c)] {
			out = append(out, c)
		}
	}
	return out
}

func SaveApprovals(cwd, configPath string, commands []HostCommand) error {
	keys := readApprovals(cwd)
	seen := map[string]bool{}
	for _, k := range keys {
		seen[k] = true
	}
	for _, c := range commands {
		if k := approvalKey(configPath, c); !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	if keys == nil {
		keys = []string{}
	}
	data, _ := json.MarshalIndent(keys, "", "  ")
	return store.WriteAtomic(filepath.Join(cwd, ApprovalsFile), append(data, '\n'), 0o600)
}
