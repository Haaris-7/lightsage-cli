package report

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/checks"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type RenderOptions struct {
	Color bool
	// MaxFindings is how many findings to list before "and N more"; 0 means 10.
	MaxFindings int
	NoFooter    bool
}

// ColorEnabled is true only on a terminal, and never with NO_COLOR set.
func ColorEnabled(isTTY bool, getenv func(string) (string, bool)) bool {
	_, noColor := getenv("NO_COLOR")
	return isTTY && !noColor
}

type painter bool

func (p painter) wrap(code, text string) string {
	if !p {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (p painter) bold(t string) string   { return p.wrap("1", t) }
func (p painter) dim(t string) string    { return p.wrap("2", t) }
func (p painter) red(t string) string    { return p.wrap("31", t) }
func (p painter) green(t string) string  { return p.wrap("32", t) }
func (p painter) yellow(t string) string { return p.wrap("33", t) }

var scoreLabel = map[types.RunKind]string{
	types.Discovery:  "Agent Discovery",
	types.Preference: "Agent Preference",
	types.Experience: "Agent Experience",
}

func scoreLine(kind types.RunKind, misses string, total int) string {
	switch kind {
	case types.Discovery:
		return fmt.Sprintf("not mentioned in %s of %d prompt runs", misses, total)
	case types.Preference:
		return fmt.Sprintf("lost to a competitor in %s of %d eval runs", misses, total)
	}
	return fmt.Sprintf("failed %s of %d eval runs", misses, total)
}

const Hosted = "Track this over time, against competitors, and in ChatGPT: lightsage auth login"

const labelWidth = 19

func findingLine(f types.Finding) string {
	if n := len(f.Runs); n > 1 {
		return fmt.Sprintf("%s (%d runs)", f.Message, n)
	}
	return f.Message
}

func padEnd(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return s + strings.Repeat(" ", n-len(s))
}

func padStart(s string, n int) string {
	if len(s) >= n {
		return s
	}
	return strings.Repeat(" ", n-len(s)) + s
}

func undecidedRuns(findings []types.Finding, kind types.RunKind) int {
	runs := map[string]bool{}
	for _, f := range findings {
		if f.RuleID == checks.Undecided && f.Score == kind {
			for _, r := range f.Runs {
				runs[r.RunID] = true
			}
		}
	}
	return len(runs)
}

func RenderScorecard(card types.Scorecard, o RenderOptions) string {
	p := painter(o.Color)
	max := o.MaxFindings
	if max == 0 {
		max = 10
	}
	lines := []string{}
	shown := 0
	for _, kind := range types.RunKinds {
		s := card.Scores[kind]
		if s.Total == 0 {
			continue
		}
		shown++
		count := p.green(fmt.Sprint(s.Misses))
		if s.Misses > 0 {
			count = p.red(fmt.Sprint(s.Misses))
		}
		line := scoreLine(kind, count, s.Total)
		if n := undecidedRuns(card.Findings, kind); n > 0 {
			line += fmt.Sprintf(" (%s undecided)", p.yellow(fmt.Sprint(n)))
		}
		lines = append(lines, p.bold(padEnd(scoreLabel[kind], labelWidth))+line)
	}
	if shown == 0 {
		lines = append(lines, "No runs.")
	}
	lines = append(lines, "")
	if len(card.Findings) == 0 {
		lines = append(lines, "No findings.")
	} else {
		lines = append(lines, p.bold("Findings:"))
		width := len(fmt.Sprint(min(max, len(card.Findings))))
		for i, f := range card.Findings {
			if i >= max {
				break
			}
			lines = append(lines, fmt.Sprintf("  %s %s", p.dim(padStart(fmt.Sprint(i+1), width)+"."), findingLine(f)))
		}
		if more := len(card.Findings) - max; more > 0 {
			lines = append(lines, fmt.Sprintf("  …and %d more. See them all with -o json.", more))
		}
	}
	if !o.NoFooter {
		lines = append(lines, "", p.dim(Hosted))
	}
	return strings.Join(lines, "\n")
}

var harnessLabel = map[string]string{"claude-code": "Claude Code", "codex": "Codex", "opencode": "OpenCode", "pi": "Pi"}

func agentNames(agents []types.AgentID) string {
	names := []string{}
	for _, a := range agents {
		harness, _, _ := strings.Cut(string(a), ":")
		name, ok := harnessLabel[harness]
		if !ok {
			name = string(a)
		}
		if !contains(names, name) {
			names = append(names, name)
		}
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func times(n int) string {
	switch n {
	case 1:
		return "once"
	case 2:
		return "twice"
	}
	return fmt.Sprintf("%d times", n)
}

var endsSentence = regexp.MustCompile(`[.!?]$`)

func sentence(text string) string {
	if text == "" {
		return ""
	}
	t := strings.TrimSpace(text)
	if !endsSentence.MatchString(t) {
		t += "."
	}
	return " " + t
}

func experienceItems(card types.Scorecard) ([]types.ItemScore, map[string]types.ItemScore) {
	list := []types.ItemScore{}
	byID := map[string]types.ItemScore{}
	for _, i := range card.Items {
		if i.Kind != types.Experience {
			continue
		}
		if _, seen := byID[i.ItemID]; !seen {
			list = append(list, i)
		}
		byID[i.ItemID] = i
	}
	return list, byID
}

// RenderCompare shows Agent Experience before and after, with the evals that were fixed, are new failures, or still fail.
func RenderCompare(before, after types.Scorecard, color bool) string {
	p := painter(color)
	was, now := before.Scores[types.Experience].Misses, after.Scores[types.Experience].Misses
	nowText := padStart(fmt.Sprint(now), 8)
	switch {
	case now < was:
		nowText = p.green(nowText)
	case now > was:
		nowText = p.red(nowText)
	}
	lines := []string{
		strings.Repeat(" ", 21) + "Before   After",
		padEnd(scoreLabel[types.Experience], 21) + padStart(fmt.Sprint(was), 4) + nowText + "    failed",
		"",
	}
	_, old := experienceItems(before)
	items, _ := experienceItems(after)
	changes := []string{}
	for _, item := range items {
		prior, hadPrior := old[item.ItemID]
		name := item.Name
		if name == "" {
			name = item.ItemID
		}
		name = `"` + name + `"`
		switch {
		case hadPrior && prior.Misses > 0 && item.Misses == 0:
			before := ""
			if prior.TopReason != "" {
				before = " Before:" + sentence(prior.TopReason)
			}
			changes = append(changes, p.green(padEnd("Fixed", 8))+name+" now passes."+before)
		case (!hadPrior || prior.Misses == 0) && item.Misses > 0:
			on := agentNames(item.AgentsMissed)
			if on != "" {
				on = " on " + on
			}
			changes = append(changes, fmt.Sprintf("%s%s failed %s%s.%s", p.red(padEnd("New", 8)), name, times(item.Misses), on, sentence(item.TopReason)))
		case hadPrior && prior.Misses > 0 && item.Misses > 0:
			changes = append(changes, fmt.Sprintf("%s%s failed %d of %d runs.%s", p.yellow(padEnd("Still", 8)), name, item.Misses, item.Total, sentence(item.TopReason)))
		}
	}
	if len(changes) == 0 {
		changes = []string{"No eval changed."}
	}
	return strings.Join(append(lines, changes...), "\n")
}
