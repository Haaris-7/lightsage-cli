package judge

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type Rejected struct {
	Verdict types.JudgeVerdict `json:"verdict"`
	Reason  string             `json:"reason"`
}

type VerdictCheck struct {
	Accepted []types.JudgeVerdict
	Rejected []Rejected
	Missing  []string
}

var (
	spaces      = regexp.MustCompile(`\s+`)
	trailingDot = regexp.MustCompile(`[.\s]+$`)
	digits      = regexp.MustCompile(`^\d+$`)
)

func normalizeCriterion(text string) string {
	return strings.TrimSpace(trailingDot.ReplaceAllString(spaces.ReplaceAllString(strings.ToLower(text), " "), ""))
}

// SeqProblem says why the seqs can't back a verdict, or "" when they all name real events.
func SeqProblem(seqs []int, t types.Transcript) string {
	if len(seqs) == 0 {
		return "it cites no events"
	}
	known := map[int]bool{}
	for _, e := range t.Events {
		known[e.Seq] = true
	}
	unknown := []string{}
	for _, s := range seqs {
		if !known[s] {
			unknown = append(unknown, strconv.Itoa(s))
		}
	}
	if len(unknown) > 0 {
		return fmt.Sprintf("it cites events that don't exist (%s)", strings.Join(unknown, ", "))
	}
	return ""
}

// CheckVerdicts keeps verdicts that name a known criterion (by number or text) and cite only real events.
func CheckVerdicts(verdicts []types.JudgeVerdict, t types.Transcript, criteria []string) VerdictCheck {
	byCriterion := map[int]types.JudgeVerdict{}
	rejected := []Rejected{}
	for _, v := range verdicts {
		index := -1
		if digits.MatchString(v.Criterion) {
			if n, err := strconv.Atoi(v.Criterion); err == nil && n-1 >= 0 && n-1 < len(criteria) {
				index = n - 1
			}
		}
		if index < 0 {
			for i, c := range criteria {
				if normalizeCriterion(c) == normalizeCriterion(v.Criterion) {
					index = i
					break
				}
			}
		}
		if index < 0 {
			rejected = append(rejected, Rejected{v, fmt.Sprintf("unknown criterion %q", v.Criterion)})
			continue
		}
		if problem := SeqProblem(v.Seqs, t); problem != "" {
			rejected = append(rejected, Rejected{v, problem})
			continue
		}
		if _, dup := byCriterion[index]; dup {
			rejected = append(rejected, Rejected{v, fmt.Sprintf("a second verdict for criterion %d", index+1)})
			continue
		}
		v.Criterion = criteria[index]
		byCriterion[index] = v
	}
	out := VerdictCheck{Accepted: []types.JudgeVerdict{}, Rejected: rejected, Missing: []string{}}
	for i, c := range criteria {
		if v, ok := byCriterion[i]; ok {
			out.Accepted = append(out.Accepted, v)
		} else {
			out.Missing = append(out.Missing, c)
		}
	}
	return out
}
