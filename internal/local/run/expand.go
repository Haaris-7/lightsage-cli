package run

import (
	"slices"

	"github.com/lightsagehq/lightsage-cli/internal/local/ids"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type ExpandOptions struct {
	Agents  []types.AgentID
	Samples int
	// Kinds are the scores to run; empty runs all three.
	Kinds []types.RunKind
	// EvalKinds keeps only Agent Experience evals of these kinds.
	EvalKinds []types.EvalKind
	// IDs keeps only these prompt, preference or eval ids; nil keeps every one.
	IDs []string
}

type item struct {
	kind     types.RunKind
	id       string
	prompt   string
	evalKind types.EvalKind
}

func items(c *types.Config) []item {
	out := []item{}
	for _, p := range c.Prompts {
		out = append(out, item{kind: types.Discovery, id: p.ID, prompt: p.Text})
	}
	for _, p := range c.Preference {
		out = append(out, item{kind: types.Preference, id: p.ID, prompt: p.Prompt})
	}
	for _, e := range c.Evals {
		out = append(out, item{kind: types.Experience, id: e.ID, prompt: e.Prompt, evalKind: e.Kind})
	}
	return out
}

// UnknownIDs returns the ids that name nothing in the config.
func UnknownIDs(c *types.Config, wanted []string) []string {
	known := map[string]bool{}
	for _, i := range items(c) {
		known[i.id] = true
	}
	out := []string{}
	for _, id := range wanted {
		if !known[id] {
			out = append(out, id)
		}
	}
	return out
}

// ExpandRuns returns each prompt, preference eval and custom eval × agent × sample, in config order.
func ExpandRuns(c *types.Config, o ExpandOptions) []types.Run {
	kinds := o.Kinds
	if len(kinds) == 0 {
		kinds = types.RunKinds
	}
	runs := []types.Run{}
	for _, it := range items(c) {
		if !slices.Contains(kinds, it.kind) {
			continue
		}
		if o.IDs != nil && !slices.Contains(o.IDs, it.id) {
			continue
		}
		if len(o.EvalKinds) > 0 && (it.evalKind == "" || !slices.Contains(o.EvalKinds, it.evalKind)) {
			continue
		}
		for _, agent := range o.Agents {
			for sample := 0; sample < o.Samples; sample++ {
				runs = append(runs, types.Run{
					ID: ids.Run(it.kind, it.id, agent, sample), Kind: it.kind, ItemID: it.id, EvalKind: it.evalKind,
					Agent: agent, Sample: sample, Prompt: it.prompt,
				})
			}
		}
	}
	return runs
}
