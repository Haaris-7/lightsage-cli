package checks

import (
	"fmt"
	"slices"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type Result struct {
	RuleVerdicts []types.RuleVerdict
	Findings     []types.Finding
}

func finding(run types.Run, ruleID, severity, message string, seqs []int, key string) types.Finding {
	ref := types.RunRef{RunID: run.ID}
	if len(seqs) > 0 {
		ref.Seq = seqs[0]
	}
	return types.Finding{RuleID: ruleID, Score: run.Kind, Severity: severity, Message: message, Runs: []types.RunRef{ref}, ItemID: run.ItemID, Key: key}
}

// Run evaluates the eval's own rule checks and the built-in rules. For preference runs, put the judged
// outcome in ctx.Preference so lost-to-competitor can use the agent's reasons.
func Run(ctx types.RuleContext, rules []types.Rule) Result {
	if rules == nil {
		rules = BuiltinRules
	}
	verdicts := []types.RuleVerdict{}
	if e := EvalFor(ctx); e != nil {
		for _, check := range e.Rules {
			verdicts = append(verdicts, EvaluateRuleCheck(check, ctx))
		}
	}
	findings := []types.Finding{}
	for _, rule := range rules {
		if !slices.Contains(rule.AppliesTo, ctx.Run.Kind) {
			continue
		}
		for _, i := range rule.Check(ctx) {
			findings = append(findings, finding(ctx.Run, rule.ID, i.Severity, i.Message, i.Seqs, i.Key))
		}
	}
	label := ItemLabel(ctx)
	for _, v := range verdicts {
		if !v.Pass {
			findings = append(findings, finding(ctx.Run, v.RuleID, "error", fmt.Sprintf("\"%s\": %s.", label, v.Message), v.Seqs, "check:"+v.RuleID+":"+v.Message))
		}
	}
	return Result{RuleVerdicts: verdicts, Findings: findings}
}

// Undecided is the rule ID of findings for runs the judge couldn't call either way. They count as misses.
const Undecided = "undecided"

// UndecidedFinding reports a run that couldn't be called pass or fail, with why.
func UndecidedFinding(run types.Run, what, reason string, seqs []int, key string) types.Finding {
	return finding(run, Undecided, "error", undecidedMessage(what, reason), seqs, Undecided+":"+key)
}

func undecidedMessage(what, reason string) string {
	message := "Undecided: " + what
	if reason = strings.TrimSpace(reason); reason != "" {
		message += ": " + reason
	}
	return message
}

// JudgeFindings turns the criteria the judge failed or couldn't decide into findings.
func JudgeFindings(run types.Run, verdicts []types.JudgeVerdict, label string) []types.Finding {
	if label == "" {
		label = run.ItemID
	}
	out := []types.Finding{}
	for _, v := range verdicts {
		switch {
		case v.Pass == nil:
			out = append(out, UndecidedFinding(run, fmt.Sprintf("\"%s\"", label), v.Reason, v.Seqs, v.Criterion))
		case !*v.Pass:
			out = append(out, finding(run, "judge", "error", fmt.Sprintf("\"%s\": %s", label, v.Reason), v.Seqs, "judge:"+v.Criterion))
		}
	}
	return out
}
