package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

const File = "lightsage.yaml"

type Loaded struct {
	// Config is nil when the file has errors that stop it from being read.
	Config *types.Config
	Issues []types.ConfigIssue
	Path   string
	Text   string
}

func (l Loaded) Errors() []types.ConfigIssue {
	out := []types.ConfigIssue{}
	for _, i := range l.Issues {
		if i.Severity == "error" {
			out = append(out, i)
		}
	}
	return out
}

type ConfigError struct {
	File   string
	Issues []types.ConfigIssue
}

func (e *ConfigError) Error() string {
	lines := []string{e.File + " has errors:"}
	for _, i := range e.Issues {
		lines = append(lines, FormatIssue(i))
	}
	return strings.Join(lines, "\n")
}

func FormatIssue(i types.ConfigIssue) string {
	at := ""
	if i.Path != "" {
		at = " at " + i.Path
	}
	return fmt.Sprintf("  %s%s: %s", i.Severity, at, i.Message)
}

type ParseOptions struct {
	BaseDir           string
	AllowOutsidePaths bool
}

func Parse(text string, opts ParseOptions) Loaded {
	var doc any
	if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
		return Loaded{Text: text, Issues: []types.ConfigIssue{{Severity: "error", Message: err.Error()}}}
	}
	cfg, issues := fromValue(doc)
	if cfg == nil {
		return Loaded{Text: text, Issues: issues}
	}
	return Loaded{Config: cfg, Text: text, Issues: Validate(cfg, ValidateOptions{BaseDir: opts.BaseDir, AllowOutsidePaths: opts.AllowOutsidePaths})}
}

func Load(file string, allowOutside bool) (Loaded, error) {
	if file == "" {
		file = File
	}
	full, err := filepath.Abs(file)
	if err != nil {
		return Loaded{}, err
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return Loaded{Path: full}, err
	}
	l := Parse(string(data), ParseOptions{BaseDir: filepath.Dir(full), AllowOutsidePaths: allowOutside})
	l.Path = full
	return l, nil
}

// Require loads the config and fails with a ConfigError when it has any error-level issue.
func Require(file string, allowOutside bool) (Loaded, error) {
	l, err := Load(file, allowOutside)
	if err != nil {
		return l, err
	}
	if errs := l.Errors(); l.Config == nil || len(errs) > 0 {
		return l, &ConfigError{File: l.Path, Issues: errs}
	}
	return l, nil
}

func IsNotExist(err error) bool { return errors.Is(err, os.ErrNotExist) }
