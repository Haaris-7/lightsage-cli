package main

import (
	"errors"
	"fmt"
	"os"

	generatedcli "github.com/lightsagehq/lightsage-cli/internal/cli"
	"github.com/lightsagehq/lightsage-cli/internal/customcli"
)

// version and buildTime can be set at build time using Go linker flags.
var version string
var buildTime string

func main() {
	if version != "" {
		generatedcli.Version = version
	}
	if buildTime != "" {
		generatedcli.BuildTime = buildTime
	}

	if err := customcli.Execute(); err != nil {
		var rendered interface{ Rendered() bool }
		if !errors.As(err, &rendered) || !rendered.Rendered() {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(customcli.ExitCode(err))
	}
}
