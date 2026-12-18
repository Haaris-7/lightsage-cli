package run

import (
	"context"
	"fmt"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/draft"
	"github.com/lightsagehq/lightsage-cli/internal/local/runner/docker"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

const DraftTimeout = 900

var draftFile = docker.BoxWorkdir + "/lightsage.yaml"

type AgentDraftOptions struct {
	Runner  types.Runner
	Image   string
	Agent   SelectedAgent
	Brief   string
	Timeout float64
	// HandleSignals removes the container on Ctrl-C, SIGTERM or SIGHUP.
	HandleSignals bool
	Interrupt     InterruptOptions
}

// DraftWithAgent has the user's agent write lightsage.yaml from the brief, headless in a box, and returns the file.
func DraftWithAgent(ctx context.Context, o AgentDraftOptions) (string, error) {
	tracker := NewBoxTracker(o.Runner)
	prompt := strings.Join([]string{
		draft.InstructionsForAgent(o.Brief, "lightsage.yaml"),
		"",
		"---",
		"",
		"`lightsage` isn't installed in this container. Write ./lightsage.yaml, check it against the schema and rules in the brief yourself, and stop; it is validated after you finish.",
	}, "\n")
	stop := func() {}
	if o.HandleSignals {
		stop = OnInterrupt(tracker.CloseAll, o.Interrupt)
	}
	defer func() {
		stop()
		tracker.CloseAll()
	}()
	timeout := o.Timeout
	if timeout == 0 {
		timeout = DraftTimeout
	}
	out, err := RunAgentInBox(ctx, AgentRunInput{
		Tracker: tracker, Image: o.Image, Driver: o.Agent.Driver, Credentials: o.Agent.Credentials, Model: o.Agent.Model,
		Prompt: prompt, WebSearch: true, Timeout: timeout, Collect: []string{draftFile}, Labels: map[string]string{"lightsage.role": "draft"},
	})
	if err != nil {
		return "", err
	}
	text := out.Collected[draftFile]
	if text == nil || strings.TrimSpace(*text) == "" {
		why := ""
		if out.Error != "" {
			why = " (" + out.Error + ")"
		}
		return "", fmt.Errorf("%s didn't write lightsage.yaml%s", o.Agent.Driver.Label, why)
	}
	return *text, nil
}
