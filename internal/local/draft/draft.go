package draft

import (
	"context"
	"os"
	"path/filepath"

	"github.com/lightsagehq/lightsage-cli/internal/local/config"
	"github.com/lightsagehq/lightsage-cli/internal/local/readers"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

// Confirm is asked before running the config's commands (CLI `--help`, stdio MCP servers) on this
// machine and says whether they may run. Without one they don't run.
type Confirm func(commands []HostCommand, configText string) (bool, error)

type PrepareOptions struct {
	Read   readers.ReadProductOptions
	Inputs readers.ProductInputs
	Kinds  []types.EvalKind
	// ConfigPath is the config file; when it exists and loads, its inputs are read too.
	ConfigPath   string
	Confirm      Confirm
	AllowOutside bool
}

type Prepared struct {
	Summary readers.ProductSummary
	Kinds   []types.EvalKind
	Brief   string
}

// Prepare reads the product (from the given inputs and any existing config) and builds the brief.
func Prepare(ctx context.Context, o PrepareOptions) (Prepared, error) {
	all := o.Inputs
	var skipped []readers.ReaderError
	if _, err := os.Stat(o.ConfigPath); err == nil {
		if loaded, err := config.Load(o.ConfigPath, false); err == nil && loaded.Config != nil {
			fromConfig := readers.InputsFromConfig(loaded.Config, filepath.Dir(o.ConfigPath), o.AllowOutside)
			if commands := HostCommands(fromConfig); len(commands) > 0 {
				ok := false
				if o.Confirm != nil {
					var err error
					if ok, err = o.Confirm(commands, loaded.Text); err != nil {
						return Prepared{}, err
					}
				}
				if !ok {
					fromConfig = WithoutHostCommands(fromConfig)
					for _, c := range commands {
						skipped = append(skipped, readers.ReaderError{Reader: c.Kind, Source: c.Command, Message: "not run: it comes from the config and wasn't confirmed"})
					}
				}
			}
			all = readers.MergeInputs(o.Inputs, fromConfig)
		}
	}
	summary := readers.ReadProduct(ctx, all, o.Read)
	summary.Errors = append(summary.Errors, skipped...)
	kinds := o.Kinds
	if len(kinds) == 0 {
		kinds = KindsFromSummary(summary)
	}
	return Prepared{Summary: summary, Kinds: kinds, Brief: BuildBrief(summary, BriefOptions{Kinds: kinds, ConfigPath: filepath.Base(o.ConfigPath)})}, nil
}
