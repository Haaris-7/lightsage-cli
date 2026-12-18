package hosted

import (
	"encoding/json"
	"math"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/lightsagehq/lightsage-cli/internal/local/redact"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

const (
	MaxTranscriptBytes  = 1_000_000
	MaxTranscriptsBytes = 16_000_000
	maxText             = 4000
	maxPrompt           = 20000
	MaxAnswer           = 100000
	maxName             = 200
	maxSeqs             = 200
)

// Upload is the body of POST /v2/local-runs.
type Upload struct {
	SessionID  string          `json:"session_id"`
	CLIVersion string          `json:"cli_version"`
	Command    string          `json:"command"`
	StartedAt  string          `json:"started_at"`
	FinishedAt *string         `json:"finished_at"`
	Brand      UploadBrand     `json:"brand"`
	Agents     []types.AgentID `json:"agents"`
	Scorecard  UploadScorecard `json:"scorecard"`
	Results    []UploadResult  `json:"results"`
}

type UploadBrand struct {
	Name   string `json:"name"`
	Domain string `json:"domain"`
}

type UploadScorecard struct {
	Scores   map[types.RunKind]types.ScoreCount `json:"scores"`
	Items    []UploadItem                       `json:"items"`
	Findings []UploadFinding                    `json:"findings"`
}

type UploadItem struct {
	Kind         types.RunKind   `json:"kind"`
	ItemID       string          `json:"item_id"`
	EvalKind     *string         `json:"eval_kind"`
	Name         *string         `json:"name"`
	Misses       int             `json:"misses"`
	Total        int             `json:"total"`
	TopReason    *string         `json:"top_reason"`
	AgentsMissed []types.AgentID `json:"agents_missed"`
}

type UploadRunRef struct {
	RunID string `json:"run_id"`
	Seq   *int   `json:"seq"`
}

type UploadFinding struct {
	RuleID   string         `json:"rule_id"`
	Score    types.RunKind  `json:"score"`
	Severity string         `json:"severity"`
	Message  string         `json:"message"`
	ItemID   *string        `json:"item_id"`
	Runs     []UploadRunRef `json:"runs"`
}

type UploadRuleVerdict struct {
	RuleID  string `json:"rule_id"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
	Seqs    []int  `json:"seqs"`
}

type UploadJudgeVerdict struct {
	Criterion string `json:"criterion"`
	Passed    *bool  `json:"passed"`
	Reason    string `json:"reason"`
	Seqs      []int  `json:"seqs"`
}

type UploadPreference struct {
	Winner  string   `json:"winner"`
	Reasons []string `json:"reasons"`
	Seqs    []int    `json:"seqs"`
}

type UploadResult struct {
	RunID         string               `json:"run_id"`
	Kind          types.RunKind        `json:"kind"`
	ItemID        string               `json:"item_id"`
	EvalKind      *string              `json:"eval_kind"`
	Agent         types.AgentID        `json:"agent"`
	Sample        int                  `json:"sample"`
	Prompt        string               `json:"prompt"`
	Status        types.RunStatus      `json:"status"`
	Error         *string              `json:"error"`
	Miss          bool                 `json:"miss"`
	DurationMs    int64                `json:"duration_ms"`
	RuleVerdicts  []UploadRuleVerdict  `json:"rule_verdicts"`
	JudgeVerdicts []UploadJudgeVerdict `json:"judge_verdicts"`
	Preference    *UploadPreference    `json:"preference"`
	Answer        *string              `json:"answer,omitempty"`
	Topic         *string              `json:"topic,omitempty"`
	Branded       *bool                `json:"branded,omitempty"`
	Competitor    *UploadCompetitor    `json:"competitor,omitempty"`
	Surface       *UploadSurface       `json:"surface,omitempty"`
	Transcript    []types.Event        `json:"transcript,omitempty"`
}

// UploadCompetitor is the competitor a preference eval compares the brand with.
type UploadCompetitor struct {
	Name    string   `json:"name"`
	Domain  *string  `json:"domain"`
	Aliases []string `json:"aliases"`
}

// UploadSurface says what an experience eval tests, so the app can file it under the brand's matching
// CLI, MCP server or SDK. It never holds env values or tokens.
type UploadSurface struct {
	Binary    *string `json:"binary,omitempty"`
	URL       *string `json:"url,omitempty"`
	Command   *string `json:"command,omitempty"`
	Ecosystem *string `json:"ecosystem,omitempty"`
	Package   *string `json:"package,omitempty"`
}

type Input struct {
	Session   types.Session
	Scorecard types.Scorecard
	Results   []types.RunResult
	Brand     types.Brand
	Version   string
	// Transcripts maps run ids to transcript events, only when the user asked to upload them.
	Transcripts map[string][]types.Event
	// TranscriptOrder is the order to fit transcripts in; the results' order when empty.
	TranscriptOrder []string
	// Config is the lightsage.yaml the session ran, for prompt topics, competitors and what each eval tests.
	Config *types.Config
	// Answers maps discovery and preference run ids to the agent's final answer.
	Answers map[string]string
	// Secrets are values to replace with *** in answers and commands.
	Secrets []string
}

func clip(text string, max int) string {
	if utf8.RuneCountInString(text) > max {
		return string([]rune(text)[:max-1]) + "…"
	}
	return text
}

func clipPtr(text string, max int) *string {
	if text == "" {
		return nil
	}
	s := clip(text, max)
	return &s
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func seqs(values []int) []int {
	if values == nil {
		return []int{}
	}
	if len(values) > maxSeqs {
		return values[:maxSeqs]
	}
	return values
}

func item(i types.ItemScore) UploadItem {
	missed := i.AgentsMissed
	if missed == nil {
		missed = []types.AgentID{}
	}
	return UploadItem{Kind: i.Kind, ItemID: i.ItemID, EvalKind: optional(string(i.EvalKind)), Name: clipPtr(i.Name, maxPrompt), Misses: i.Misses, Total: i.Total, TopReason: clipPtr(i.TopReason, maxText), AgentsMissed: missed}
}

func finding(f types.Finding) UploadFinding {
	runs := []UploadRunRef{}
	for i, r := range f.Runs {
		if i >= 500 {
			break
		}
		ref := UploadRunRef{RunID: r.RunID}
		if r.Seq != 0 {
			seq := r.Seq
			ref.Seq = &seq
		}
		runs = append(runs, ref)
	}
	return UploadFinding{RuleID: f.RuleID, Score: f.Score, Severity: f.Severity, Message: clip(f.Message, maxText), ItemID: optional(f.ItemID), Runs: runs}
}

func clipName(text string) *string {
	return clipPtr(strings.TrimSpace(text), maxName)
}

func competitor(c types.Competitor) *UploadCompetitor {
	aliases := []string{}
	for i, a := range c.Aliases {
		if i >= 50 {
			break
		}
		aliases = append(aliases, clip(a, maxName))
	}
	return &UploadCompetitor{Name: clip(c.Name, maxName), Domain: clipPtr(c.Domain, 253), Aliases: aliases}
}

// serverURL keeps only the scheme, host and path of an MCP server's URL: queries and user info can hold tokens.
func serverURL(raw string) *string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" {
		return nil
	}
	clean := (&url.URL{Scheme: u.Scheme, Host: u.Host, Path: u.Path}).String()
	return clipPtr(clean, 2000)
}

func surface(e types.CustomEval, secrets []string) *UploadSurface {
	var s UploadSurface
	switch {
	case e.CLI != nil:
		s.Binary = clipName(e.CLI.Bin)
	case e.MCP != nil:
		s.URL = serverURL(e.MCP.URL)
		if e.MCP.Command != "" {
			s.Command = clipPtr(redact.String(e.MCP.Command, secrets), 2000)
		}
	case e.SDK != nil:
		s.Ecosystem = optional(e.SDK.Ecosystem)
		s.Package = clipName(e.SDK.Package)
	}
	if s == (UploadSurface{}) {
		return nil
	}
	return &s
}

// describe adds what the app needs to save a run in its own prompts and evals: the answer, the prompt's
// topic, the competitor or what the eval tests.
func describe(out *UploadResult, r types.RunResult, in Input) {
	if r.Run.Kind == types.Discovery || r.Run.Kind == types.Preference {
		answer := clip(redact.String(in.Answers[r.Run.ID], in.Secrets), MaxAnswer)
		out.Answer = &answer
	}
	cfg := in.Config
	if cfg == nil {
		return
	}
	switch r.Run.Kind {
	case types.Discovery:
		for _, p := range cfg.Prompts {
			if p.ID == r.Run.ItemID {
				out.Topic = clipName(p.Topic)
				branded := p.Branded
				out.Branded = &branded
			}
		}
	case types.Preference:
		for _, p := range cfg.Preference {
			if p.ID != r.Run.ItemID {
				continue
			}
			for _, c := range cfg.Competitors {
				if strings.EqualFold(c.Name, p.Competitor) {
					out.Competitor = competitor(c)
				}
			}
		}
	case types.Experience:
		for _, e := range cfg.Evals {
			if e.ID == r.Run.ItemID {
				out.Surface = surface(e, in.Secrets)
			}
		}
	}
}

func result(r types.RunResult, transcript []types.Event) UploadResult {
	out := UploadResult{
		RunID: r.Run.ID, Kind: r.Run.Kind, ItemID: r.Run.ItemID, EvalKind: optional(string(r.Run.EvalKind)), Agent: r.Run.Agent, Sample: r.Run.Sample,
		Prompt: clip(r.Run.Prompt, maxPrompt), Status: r.Status, Error: clipPtr(r.Error, maxText), Miss: r.Miss,
		DurationMs: int64(math.Max(0, math.Round(float64(r.DurationMs)))), RuleVerdicts: []UploadRuleVerdict{}, JudgeVerdicts: []UploadJudgeVerdict{},
		Transcript: transcript,
	}
	for _, v := range r.RuleVerdicts {
		out.RuleVerdicts = append(out.RuleVerdicts, UploadRuleVerdict{RuleID: v.RuleID, Passed: v.Pass, Message: clip(v.Message, maxText), Seqs: seqs(v.Seqs)})
	}
	for _, v := range r.JudgeVerdicts {
		out.JudgeVerdicts = append(out.JudgeVerdicts, UploadJudgeVerdict{Criterion: clip(v.Criterion, maxText), Passed: v.Pass, Reason: clip(v.Reason, maxText), Seqs: seqs(v.Seqs)})
	}
	if p := r.Preference; p != nil {
		reasons := []string{}
		for i, x := range p.Reasons {
			if i >= 50 {
				break
			}
			reasons = append(reasons, clip(x, maxText))
		}
		out.Preference = &UploadPreference{Winner: p.Winner, Reasons: reasons, Seqs: seqs(p.Seqs)}
	}
	return out
}

// BuildUpload maps a stored session to the upload body, with the runs whose transcripts were too large to send:
// each run's transcript can be up to 1 MB, all of them up to 16 MB.
func BuildUpload(in Input) (Upload, []string) {
	kept := map[string][]types.Event{}
	skipped := []string{}
	order := in.TranscriptOrder
	if len(order) == 0 {
		for _, r := range in.Results {
			order = append(order, r.Run.ID)
		}
	}
	total := 0
	for _, id := range order {
		events, ok := in.Transcripts[id]
		if !ok {
			continue
		}
		data, _ := json.Marshal(events)
		size := len(data)
		if size > MaxTranscriptBytes || total+size > MaxTranscriptsBytes {
			skipped = append(skipped, id)
			continue
		}
		total += size
		kept[id] = events
	}
	s, card := in.Session, in.Scorecard
	upload := Upload{
		SessionID: s.ID, CLIVersion: in.Version, Command: s.Command, StartedAt: s.StartedAt, FinishedAt: optional(s.EndedAt),
		Brand: UploadBrand{Name: in.Brand.Name, Domain: in.Brand.Domain}, Agents: s.Agents,
		Scorecard: UploadScorecard{Scores: card.Scores, Items: []UploadItem{}, Findings: []UploadFinding{}},
		Results:   []UploadResult{},
	}
	for _, i := range card.Items {
		upload.Scorecard.Items = append(upload.Scorecard.Items, item(i))
	}
	for _, f := range card.Findings {
		upload.Scorecard.Findings = append(upload.Scorecard.Findings, finding(f))
	}
	for _, r := range in.Results {
		out := result(r, kept[r.Run.ID])
		describe(&out, r, in)
		upload.Results = append(upload.Results, out)
	}
	return upload, skipped
}
