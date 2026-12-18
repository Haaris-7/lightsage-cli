package run

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/capture"
	"github.com/lightsagehq/lightsage-cli/internal/local/checks"
	"github.com/lightsagehq/lightsage-cli/internal/local/config"
	"github.com/lightsagehq/lightsage-cli/internal/local/judge"
	"github.com/lightsagehq/lightsage-cli/internal/local/report"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

const JudgeTimeout = 300

type agentJudge struct {
	tracker *BoxTracker
	image   string
	agent   SelectedAgent
	timeout float64
}

// AgentJudge uses the user's agent as the judge: each prompt runs headless in a fresh box with no
// tools, no inputs and no secrets but its login.
func AgentJudge(tracker *BoxTracker, image string, agent SelectedAgent, timeout float64) judge.Judge {
	if timeout == 0 {
		timeout = JudgeTimeout
	}
	return &agentJudge{tracker: tracker, image: image, agent: agent, timeout: timeout}
}

func (j *agentJudge) Judge(ctx context.Context, prompt string) (string, error) {
	out, err := RunAgentInBox(ctx, AgentRunInput{
		Tracker: j.tracker, Image: j.image, Driver: j.agent.Driver, Credentials: j.agent.Credentials, Model: j.agent.Model,
		Prompt: prompt, NoTools: true, Timeout: j.timeout, Labels: map[string]string{"lightsage.role": "judge"},
	})
	if err != nil {
		return "", err
	}
	if out.Error != "" {
		return "", fmt.Errorf("The judge (%s) failed: %s", j.agent.ID, out.Error)
	}
	text, _, ok := capture.FinalAnswer(types.Transcript{Meta: types.TranscriptMeta{RunID: "judge", Agent: j.agent.ID}, Events: out.Events})
	if !ok {
		return "", fmt.Errorf("The judge (%s) gave no answer", j.agent.ID)
	}
	return text, nil
}

type EvaluateInput struct {
	Config     *types.Config
	Run        types.Run
	Transcript types.Transcript
	Status     types.RunStatus
	Error      string
	Diff       *string
	Files      []string
	// Judge is optional: without one, criteria stay undecided and captures aren't second-guessed.
	Judge          judge.Judge
	TranscriptPath string
	DurationMs     int64
}

// DiscoveryUndecided says whether the capture can't tell which brands the answer mentions, so the
// judge should read it.
func DiscoveryUndecided(t types.Transcript, c types.Capture, brand types.Brand) bool {
	assistant := []string{}
	for _, e := range t.Events {
		if e.Type == "message" && e.Role == "assistant" {
			assistant = append(assistant, e.Text)
		}
	}
	if _, _, ok := capture.FinalAnswer(t); !ok {
		return len(assistant) > 0
	}
	for _, m := range c.Mentions {
		if m.IsOwnBrand {
			return false
		}
	}
	for _, text := range assistant {
		if config.Mentions(text, brand.Entity()) {
			return true
		}
	}
	return false
}

func judgedMentions(ctx context.Context, j judge.Judge, t types.Transcript, c types.Capture, cfg *types.Config) ([]types.BrandMention, error) {
	type entity struct {
		name string
		own  bool
	}
	entities := []entity{{cfg.Brand.Name, true}}
	names := []string{cfg.Brand.Name}
	for _, comp := range cfg.Competitors {
		entities = append(entities, entity{comp.Name, false})
		names = append(names, comp.Name)
	}
	reply, err := j.Judge(ctx, judge.BuildDiscoveryPrompt(t, names, c))
	if err != nil {
		return nil, err
	}
	judged, err := judge.ParseDiscoveryOutput(reply)
	if err != nil {
		return nil, err
	}
	fallback := 0
	if _, seq, ok := capture.FinalAnswer(t); ok {
		fallback = seq
	} else if len(t.Events) > 0 {
		fallback = t.Events[len(t.Events)-1].Seq
	}
	out := []types.BrandMention{}
	for _, m := range judged {
		if judge.SeqProblem(m.Seqs, t) != "" {
			continue
		}
		i := slices.IndexFunc(entities, func(e entity) bool { return strings.EqualFold(e.name, m.Brand) })
		if i < 0 || slices.ContainsFunc(out, func(o types.BrandMention) bool { return o.Brand == entities[i].name }) {
			continue
		}
		seq := fallback
		if len(m.Seqs) > 0 {
			seq = m.Seqs[0]
		}
		out = append(out, types.BrandMention{Brand: entities[i].name, IsOwnBrand: entities[i].own, Position: len(out) + 1, Recommended: m.Recommended, Seq: seq})
	}
	return out, nil
}

func preferenceOutcome(ctx context.Context, in EvaluateInput, c types.Capture) (*types.PreferenceOutcome, error) {
	competitor := ""
	for _, p := range in.Config.Preference {
		if p.ID == in.Run.ItemID {
			competitor = p.Competitor
		}
	}
	fromCapture := checks.PreferenceFromCapture(c, competitor)
	if (fromCapture != nil && fromCapture.Winner == "brand") || in.Judge == nil {
		return fromCapture, nil
	}
	judged, err := judge.Preference(ctx, in.Judge, in.Transcript, in.Config.Brand.Name, competitor, c)
	if err != nil {
		return nil, err
	}
	if judged.Winner == "unclear" && fromCapture != nil {
		out := *fromCapture
		out.Reasons = judged.Reasons
		return &out, nil
	}
	return &judged, nil
}

func undecided(criteria []string, reason string) []types.JudgeVerdict {
	out := make([]types.JudgeVerdict, len(criteria))
	for i, c := range criteria {
		out[i] = types.JudgeVerdict{Criterion: c, Reason: reason, Seqs: []int{}}
	}
	return out
}

// EvaluateRun does capture, rule checks and judging for one finished run.
func EvaluateRun(ctx context.Context, in EvaluateInput) types.RunResult {
	cfg, r, t := in.Config, in.Run, in.Transcript
	c := capture.Capture(t, cfg.Brand, cfg.Competitors)
	hasEvents := len(t.Events) > 0
	judgeError := ""
	var preference *types.PreferenceOutcome

	discoveryUndecided := ""
	if r.Kind == types.Discovery && hasEvents && DiscoveryUndecided(t, c, cfg.Brand) {
		if in.Judge == nil {
			discoveryUndecided = "No judge agent"
		} else if mentions, err := judgedMentions(ctx, in.Judge, t, c, cfg); err != nil {
			judgeError = err.Error()
			discoveryUndecided = judgeError
		} else {
			c.Mentions = mentions
		}
	}
	if r.Kind == types.Preference && hasEvents {
		var err error
		if preference, err = preferenceOutcome(ctx, in, c); err != nil {
			judgeError = err.Error()
		}
	}

	rc := types.RuleContext{Config: cfg, Run: r, Transcript: t, Capture: c, Preference: preference}
	if in.Diff != nil {
		rc.Diff = *in.Diff
	}
	res := checks.Run(rc, nil)

	criteria := []string{}
	if r.Kind == types.Experience {
		for _, e := range cfg.Evals {
			if e.ID == r.ItemID {
				criteria = e.Criteria
			}
		}
	}
	verdicts := []types.JudgeVerdict{}
	if len(criteria) > 0 {
		switch {
		case !hasEvents:
			verdicts = undecided(criteria, "The agent produced no transcript to judge")
		case in.Judge == nil:
			verdicts = undecided(criteria, "No judge agent")
		default:
			if judged, err := judge.Criteria(ctx, in.Judge, t, criteria, c, judge.Workspace{Diff: in.Diff, Files: in.Files}); err != nil {
				judgeError = err.Error()
				verdicts = undecided(criteria, judgeError)
			} else {
				verdicts = judged.Verdicts
			}
		}
	}

	findings := append(res.Findings, checks.JudgeFindings(r, verdicts, checks.ItemLabel(rc))...)
	if discoveryUndecided != "" {
		findings = slices.DeleteFunc(findings, func(f types.Finding) bool { return f.RuleID == "brand-not-mentioned" })
		seqs := []int{}
		if _, seq, ok := capture.FinalAnswer(t); ok {
			seqs = []int{seq}
		}
		what := fmt.Sprintf("does the answer to \"%s\" mention %s?", checks.ItemLabel(rc), cfg.Brand.Name)
		findings = append(findings, checks.UndecidedFinding(r, what, discoveryUndecided, seqs, "discovery"))
	}
	result := types.RunResult{
		Run: r, Status: in.Status, Error: in.Error, TranscriptPath: in.TranscriptPath, Capture: c,
		RuleVerdicts: res.RuleVerdicts, JudgeVerdicts: verdicts, Preference: preference,
		Findings: findings, DurationMs: in.DurationMs, WorkspaceFiles: in.Files,
	}
	if judgeError != "" {
		result.Findings = append(result.Findings, types.Finding{
			RuleID: "judge-error", Score: r.Kind, Severity: "warning", Message: judgeError,
			Runs: []types.RunRef{{RunID: r.ID}}, ItemID: r.ItemID, Key: "judge-error",
		})
	}
	result.Miss = report.RunMiss(result, cfg)
	return result
}
