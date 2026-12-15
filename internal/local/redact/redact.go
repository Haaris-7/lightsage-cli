package redact

import (
	"encoding/json"
	"sort"
	"strings"
)

const (
	MinSecretLength = 8
	Redacted        = "***"
)

func usable(secrets []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range secrets {
		if len(s) >= MinSecretLength && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}

// String replaces each secret value in text with ***. Values shorter than 8 characters are left alone.
func String(text string, secrets []string) string {
	for _, s := range usable(secrets) {
		text = strings.ReplaceAll(text, s, Redacted)
	}
	return text
}

// Value applies String to every string in v, at any depth, for JSON-shaped values.
func Value(v any, secrets []string) any {
	list := usable(secrets)
	if len(list) == 0 {
		return v
	}
	var walk func(any) any
	walk = func(v any) any {
		switch t := v.(type) {
		case string:
			return String(t, list)
		case []any:
			out := make([]any, len(t))
			for i, x := range t {
				out[i] = walk(x)
			}
			return out
		case map[string]any:
			out := make(map[string]any, len(t))
			for k, x := range t {
				out[k] = walk(x)
			}
			return out
		}
		return v
	}
	return walk(v)
}

// Struct redacts every string in a JSON-serialisable value by round-tripping it through JSON.
func Struct[T any](v T, secrets []string) T {
	if len(usable(secrets)) == 0 {
		return v
	}
	data, err := json.Marshal(v)
	if err != nil {
		return v
	}
	var generic any
	if json.Unmarshal(data, &generic) != nil {
		return v
	}
	data, err = json.Marshal(Value(generic, secrets))
	if err != nil {
		return v
	}
	var out T
	if json.Unmarshal(data, &out) != nil {
		return v
	}
	return out
}

// JSONSecrets returns the string values of at least 20 characters in a JSON login file: its tokens and keys.
func JSONSecrets(text string) []string {
	var parsed any
	if json.Unmarshal([]byte(text), &parsed) != nil {
		return nil
	}
	out := []string{}
	var walk func(any)
	walk = func(v any) {
		switch t := v.(type) {
		case string:
			if len(t) >= 20 {
				out = append(out, t)
			}
		case []any:
			for _, x := range t {
				walk(x)
			}
		case map[string]any:
			keys := make([]string, 0, len(t))
			for k := range t {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				walk(t[k])
			}
		}
	}
	walk(parsed)
	return out
}
