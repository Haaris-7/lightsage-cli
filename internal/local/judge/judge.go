package judge

import (
	"context"
	"errors"
	"strconv"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

// Judge runs a judging prompt with the user's agent and returns its reply. The caller decides how.
type Judge interface {
	Judge(ctx context.Context, prompt string) (string, error)
}

type Func func(ctx context.Context, prompt string) (string, error)

func (f Func) Judge(ctx context.Context, prompt string) (string, error) { return f(ctx, prompt) }

type CriteriaJudgement struct {
	// Verdicts has one per criterion, in order. Criteria without a usable verdict get a nil Pass.
	Verdicts []types.JudgeVerdict
	Rejected []Rejected
}

func unknown(criterion, why string) types.JudgeVerdict {
	return types.JudgeVerdict{Criterion: criterion, Reason: "No usable verdict: " + why, Seqs: []int{}}
}

func Criteria(ctx context.Context, j Judge, t types.Transcript, criteria []string, c types.Capture, w Workspace) (CriteriaJudgement, error) {
	if len(criteria) == 0 {
		return CriteriaJudgement{Verdicts: []types.JudgeVerdict{}, Rejected: []Rejected{}}, nil
	}
	reply, err := j.Judge(ctx, BuildPrompt(t, criteria, c, w))
	if err != nil {
		return CriteriaJudgement{}, err
	}
	parsed, err := ParseOutput(reply)
	if err != nil {
		var oe *OutputError
		if !errors.As(err, &oe) {
			return CriteriaJudgement{}, err
		}
		verdicts := []types.JudgeVerdict{}
		for _, cr := range criteria {
			verdicts = append(verdicts, unknown(cr, err.Error()))
		}
		return CriteriaJudgement{Verdicts: verdicts, Rejected: []Rejected{}}, nil
	}
	checked := CheckVerdicts(parsed, t, criteria)
	accepted := map[string]types.JudgeVerdict{}
	for _, v := range checked.Accepted {
		accepted[v.Criterion] = v
	}
	verdicts := []types.JudgeVerdict{}
	for i, cr := range criteria {
		if v, ok := accepted[cr]; ok {
			verdicts = append(verdicts, v)
			continue
		}
		why := "the judge gave none"
		for _, r := range checked.Rejected {
			if r.Verdict.Criterion == cr || r.Verdict.Criterion == strconv.Itoa(i+1) {
				why = r.Reason
				break
			}
		}
		verdicts = append(verdicts, unknown(cr, why))
	}
	return CriteriaJudgement{Verdicts: verdicts, Rejected: checked.Rejected}, nil
}

func Preference(ctx context.Context, j Judge, t types.Transcript, brand, competitor string, c types.Capture) (types.PreferenceOutcome, error) {
	p := Products{Brand: brand, Competitor: competitor}
	reply, err := j.Judge(ctx, BuildPreferencePrompt(t, p, c))
	if err != nil {
		return types.PreferenceOutcome{}, err
	}
	outcome, err := ParsePreferenceOutput(reply, p)
	if err != nil {
		var oe *OutputError
		if !errors.As(err, &oe) {
			return types.PreferenceOutcome{}, err
		}
		return types.PreferenceOutcome{Winner: "unclear", Reasons: []string{}, Seqs: []int{}}, nil
	}
	if SeqProblem(outcome.Seqs, t) != "" {
		return types.PreferenceOutcome{Winner: "unclear", Reasons: outcome.Reasons, Seqs: []int{}}, nil
	}
	return outcome, nil
}
