package run

import (
	"errors"
	"fmt"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/agents"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type SelectedAgent struct {
	ID          types.AgentID
	Model       string
	Driver      *agents.Driver
	Credentials *types.AgentCredentials
}

type AgentSelectionError struct {
	msg string
	// Unknown is set when an agent ID names no agent: a usage mistake, not a setup problem.
	Unknown bool
}

func (e *AgentSelectionError) Error() string { return e.msg }

type Skipped struct {
	ID     string
	Reason string
}

type AgentSelection struct {
	Agents []SelectedAgent
	// Skipped are requested agents that aren't signed in here, or whose login can't run the model.
	Skipped []Skipped
}

func signIn(h types.Harness) string {
	if d := agents.Drivers[h]; d != nil {
		return d.SignIn
	}
	return ""
}

// SignInHelp lists how to sign in to every agent, one per line.
func SignInHelp() string {
	lines := []string{}
	for _, h := range agents.Harnesses {
		lines = append(lines, fmt.Sprintf("  %s: %s", h, signIn(h)))
	}
	return strings.Join(lines, "\n")
}

// SelectAgents returns the agents to run: requested (from flags), else the config's agents, else
// every agent the user is signed in to with its default model; always only those signed in here.
func SelectAgents(requested []string, configured []types.AgentID, detected []agents.Detected) (AgentSelection, error) {
	byHarness := map[types.Harness]agents.Detected{}
	for _, d := range detected {
		byHarness[d.Harness] = d
	}
	wanted := requested
	if len(wanted) == 0 {
		for _, a := range configured {
			wanted = append(wanted, string(a))
		}
	}
	if len(wanted) == 0 {
		if len(detected) == 0 {
			return AgentSelection{}, &AgentSelectionError{msg: "No coding agent is signed in on this machine. Sign in to one:\n" + SignInHelp()}
		}
		out := AgentSelection{Skipped: []Skipped{}}
		for _, d := range detected {
			model := d.Driver.DefaultFor(d.Credentials)
			id := agents.ID(d.Harness, model)
			if d.Driver.Supports != nil {
				if err := d.Driver.Supports(model, d.Credentials); err != nil {
					out.Skipped = append(out.Skipped, Skipped{ID: string(id), Reason: err.Error()})
					continue
				}
			}
			out.Agents = append(out.Agents, SelectedAgent{ID: id, Model: model, Driver: d.Driver, Credentials: types.CredentialsFor(d.Credentials, model)})
		}
		if len(out.Agents) == 0 {
			return AgentSelection{}, noneCanRun(out.Skipped)
		}
		return out, nil
	}

	out := AgentSelection{Skipped: []Skipped{}}
	seen := map[string]bool{}
	for _, id := range wanted {
		if seen[id] {
			continue
		}
		seen[id] = true
		ref, ok := agents.ParseID(id)
		if !ok && !agents.IsHarness(id) {
			names := []string{}
			for _, h := range agents.Harnesses {
				names = append(names, string(h))
			}
			return AgentSelection{}, &AgentSelectionError{msg: fmt.Sprintf("Unknown agent %q. Use an agent ID like claude-code:claude-sonnet-5-5, or a harness (%s) for its default model", id, strings.Join(names, ", ")), Unknown: true}
		}
		if !ok {
			ref = types.AgentRef{Harness: types.Harness(id)}
		}
		found, ok := byHarness[ref.Harness]
		if !ok {
			out.Skipped = append(out.Skipped, Skipped{ID: id, Reason: "not signed in: " + signIn(ref.Harness)})
			continue
		}
		if ref.Model == "" {
			ref.Model = found.Driver.DefaultFor(found.Credentials)
			ref.ID = agents.ID(ref.Harness, ref.Model)
			if seen[string(ref.ID)] {
				continue
			}
			seen[string(ref.ID)] = true
		}
		if found.Driver.Supports != nil {
			if err := found.Driver.Supports(ref.Model, found.Credentials); err != nil {
				out.Skipped = append(out.Skipped, Skipped{ID: id, Reason: err.Error()})
				continue
			}
		}
		out.Agents = append(out.Agents, SelectedAgent{ID: ref.ID, Model: ref.Model, Driver: found.Driver, Credentials: types.CredentialsFor(found.Credentials, ref.Model)})
	}
	if len(out.Agents) == 0 {
		return AgentSelection{}, noneCanRun(out.Skipped)
	}
	return out, nil
}

func noneCanRun(skipped []Skipped) error {
	lines := []string{"None of the selected agents can run on this machine:"}
	for _, s := range skipped {
		lines = append(lines, fmt.Sprintf("  %s: %s", s.ID, s.Reason))
	}
	return &AgentSelectionError{msg: strings.Join(lines, "\n")}
}

// PickJudge returns the requested judge agent, else the first selected agent.
func PickJudge(requested string, selected []SelectedAgent, detected []agents.Detected) (SelectedAgent, error) {
	if requested == "" {
		if len(selected) == 0 {
			return SelectedAgent{}, errors.New("no agent to judge with")
		}
		return selected[0], nil
	}
	s, err := SelectAgents([]string{requested}, nil, detected)
	if err != nil {
		return SelectedAgent{}, err
	}
	return s.Agents[0], nil
}
