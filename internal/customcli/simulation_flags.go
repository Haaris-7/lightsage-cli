package customcli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var uuidValuePattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[1-5][0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`)

type simulationFlagSpec struct {
	commandPath []string
	from        string
	to          string
	usage       string
	parser      func(string) (json.RawMessage, string, error)
	mapValue    bool
}

func configureSimulationFlags(root *cobra.Command) error {
	specs := []simulationFlagSpec{
		{commandPath: []string{"evals", "create"}, from: "prompts", to: "prompt", usage: "Task prompt. Repeat --prompt to provide multiple prompts."},
		{commandPath: []string{"evals", "create"}, from: "judges", to: "judge", usage: "Success criterion. Repeat --judge to provide multiple judges."},
		{commandPath: []string{"evals", "create"}, from: "clis", to: "cli", usage: "Saved CLI UUID or installation command. Repeat --cli to attach multiple CLIs.", parser: parseCLIFlag},
		{commandPath: []string{"evals", "create"}, from: "mcps", to: "mcp", usage: "Saved MCP UUID, inline JSON, or @file. Repeat --mcp to attach multiple servers.", parser: parseMCPFlag},
		{commandPath: []string{"evals", "create"}, from: "setup-commands", to: "setup-command", usage: "Shell command to run before the agent starts. Repeat --setup-command to run commands sequentially.", parser: parseCommandFlag},
		{commandPath: []string{"evals", "create"}, from: "cleanup-commands", to: "cleanup-command", usage: "Best-effort shell command to run after result capture. Repeat --cleanup-command to run commands sequentially.", parser: parseCommandFlag},
		{commandPath: []string{"evals", "create"}, from: "tags", to: "tag", usage: "Eval tag. Repeat --tag to provide multiple tags."},
		{commandPath: []string{"evals", "run"}, from: "prompts", to: "prompt", usage: "Task prompt. Repeat --prompt to fan out across multiple prompts.", parser: parseStringFlag},
		{commandPath: []string{"evals", "run"}, from: "judges", to: "judge", usage: "Success criterion. Repeat --judge to provide multiple judges.", parser: parseStringFlag},
		{commandPath: []string{"evals", "run"}, from: "agent", to: "agent", usage: "Runnable agent. Repeat --agent to fan out across multiple agents.", parser: parseStringFlag},
		{commandPath: []string{"evals", "run"}, from: "clis", to: "cli", usage: "Saved CLI UUID or installation command. Repeat --cli to attach multiple CLIs.", parser: parseCLIFlag},
		{commandPath: []string{"evals", "run"}, from: "mcps", to: "mcp", usage: "Saved MCP UUID, inline JSON, or @file. Repeat --mcp to attach multiple servers.", parser: parseMCPFlag},
		{commandPath: []string{"evals", "run"}, from: "setup-commands", to: "setup-command", usage: "Shell command to run before the agent starts. Repeat --setup-command to run commands sequentially.", parser: parseCommandFlag},
		{commandPath: []string{"evals", "run"}, from: "cleanup-commands", to: "cleanup-command", usage: "Best-effort shell command to run after result capture. Repeat --cleanup-command to run commands sequentially.", parser: parseCommandFlag},
		{commandPath: []string{"evals", "run"}, from: "env", to: "env", usage: "Environment variable in KEY=VALUE form. Repeat --env to provide multiple variables.", mapValue: true},
		{commandPath: []string{"evals", "run"}, from: "skills", to: "skill", usage: "Public skill package. Repeat --skill to install multiple skills."},
		{commandPath: []string{"evals", "run"}, from: "tags", to: "tag", usage: "Eval tag. Repeat --tag to provide multiple tags."},
		{commandPath: []string{"prompts", "run"}, from: "agent", to: "agent", usage: "Runnable agent from 'agents list'. Repeat --agent to run the prompts on multiple agents instead of the configured targets.", parser: parseStringFlag},
	}

	for _, spec := range specs {
		if spec.parser != nil || spec.mapValue {
			if err := installRepeatableJSONFlag(root, spec); err != nil {
				return err
			}
		}
		if spec.from != spec.to {
			if err := renameFlag(root, spec.commandPath, spec.from, spec.to); err != nil {
				return err
			}
		}
		cmd, err := findCommand(root, spec.commandPath)
		if err != nil {
			return err
		}
		flag := cmd.Flags().Lookup(spec.to)
		if flag == nil {
			return fmt.Errorf("flag --%s not found on command %q", spec.to, strings.Join(spec.commandPath, " "))
		}
		flag.Usage = spec.usage
	}

	return nil
}

func installRepeatableJSONFlag(root *cobra.Command, spec simulationFlagSpec) error {
	cmd, err := findCommand(root, spec.commandPath)
	if err != nil {
		return err
	}
	flag := cmd.Flags().Lookup(spec.from)
	if flag == nil {
		return fmt.Errorf("flag --%s not found on command %q", spec.from, strings.Join(spec.commandPath, " "))
	}
	if spec.mapValue {
		flag.Value = &repeatableJSONMapValue{items: map[string]string{}}
	} else {
		flag.Value = &repeatableJSONValue{parser: spec.parser, seen: map[string]struct{}{}}
	}
	flag.DefValue = "[]"
	return nil
}

type repeatableJSONValue struct {
	parser func(string) (json.RawMessage, string, error)
	items  []json.RawMessage
	seen   map[string]struct{}
}

func (v *repeatableJSONValue) Set(raw string) error {
	item, key, err := v.parser(raw)
	if err != nil {
		return err
	}
	if key != "" {
		if _, exists := v.seen[key]; exists {
			return fmt.Errorf("duplicate value %q", raw)
		}
		v.seen[key] = struct{}{}
	}
	v.items = append(v.items, item)
	return nil
}

func (v *repeatableJSONValue) String() string {
	if len(v.items) == 0 {
		return "[]"
	}
	data, err := json.Marshal(v.items)
	if err != nil {
		return "[]"
	}
	return string(data)
}

func (v *repeatableJSONValue) Type() string {
	return "stringArray"
}

type repeatableJSONMapValue struct {
	items map[string]string
}

func (v *repeatableJSONMapValue) Set(raw string) error {
	key, value, ok := strings.Cut(raw, "=")
	key = strings.TrimSpace(key)
	if !ok || key == "" {
		return fmt.Errorf("environment values must use KEY=VALUE syntax")
	}
	if _, exists := v.items[key]; exists {
		return fmt.Errorf("duplicate environment variable %q", key)
	}
	v.items[key] = value
	return nil
}

func (v *repeatableJSONMapValue) String() string {
	data, err := json.Marshal(v.items)
	if err != nil {
		return "{}"
	}
	return string(data)
}

func (v *repeatableJSONMapValue) Type() string {
	return "stringArray"
}

func parseStringFlag(raw string) (json.RawMessage, string, error) {
	if raw == "" {
		return nil, "", fmt.Errorf("value cannot be empty")
	}
	data, err := json.Marshal(raw)
	return data, "", err
}

func parseCLIFlag(raw string) (json.RawMessage, string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, "", fmt.Errorf("CLI value cannot be empty")
	}
	data, err := json.Marshal(value)
	if uuidValuePattern.MatchString(value) {
		return data, "id:" + strings.ToLower(value), err
	}
	return data, "install:" + value, err
}

func parseCommandFlag(raw string) (json.RawMessage, string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, "", fmt.Errorf("command cannot be empty")
	}
	if strings.ContainsRune(value, '\x00') {
		return nil, "", fmt.Errorf("command cannot contain NUL bytes")
	}
	if len(value) > 4000 {
		return nil, "", fmt.Errorf("command cannot exceed 4000 characters")
	}
	data, err := json.Marshal(value)
	return data, "command:" + value, err
}

func parseMCPFlag(raw string) (json.RawMessage, string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return nil, "", fmt.Errorf("MCP value cannot be empty")
	}
	if uuidValuePattern.MatchString(value) {
		data, err := json.Marshal(map[string]string{"id": value})
		return data, "id:" + strings.ToLower(value), err
	}
	if strings.HasPrefix(value, "@") {
		path := strings.TrimSpace(strings.TrimPrefix(value, "@"))
		if path == "" {
			return nil, "", fmt.Errorf("MCP @file path cannot be empty")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, "", fmt.Errorf("read MCP definition %q: %w", path, err)
		}
		value = string(data)
	}

	definition, err := normalizeMCPJSON([]byte(value))
	if err != nil {
		return nil, "", err
	}
	canonical, err := json.Marshal(definition)
	if err != nil {
		return nil, "", fmt.Errorf("encode MCP definition: %w", err)
	}
	name, _ := definition["name"].(string)
	return canonical, "inline:" + name, nil
}

func normalizeMCPJSON(data []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var value map[string]any
	if err := decoder.Decode(&value); err != nil {
		return nil, fmt.Errorf("MCP value must be a UUID, inline JSON object, or @file: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("MCP JSON must contain exactly one object")
		}
		return nil, fmt.Errorf("invalid trailing MCP JSON: %w", err)
	}

	if _, hasType := value["type"]; hasType {
		name, _ := value["name"].(string)
		if strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("inline MCP JSON requires a non-empty name")
		}
		return value, nil
	}
	if len(value) != 1 {
		return nil, fmt.Errorf("MCP config maps must contain exactly one named server")
	}
	for name, rawDefinition := range value {
		definition, ok := rawDefinition.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("MCP server %q must be a JSON object", name)
		}
		if strings.TrimSpace(name) == "" {
			return nil, fmt.Errorf("MCP server name cannot be empty")
		}
		if existing, ok := definition["name"].(string); ok && existing != "" && existing != name {
			return nil, fmt.Errorf("MCP server key %q conflicts with name %q", name, existing)
		}
		definition["name"] = name
		return definition, nil
	}
	return nil, fmt.Errorf("MCP JSON object cannot be empty")
}

var _ pflag.Value = (*repeatableJSONValue)(nil)
var _ pflag.Value = (*repeatableJSONMapValue)(nil)
