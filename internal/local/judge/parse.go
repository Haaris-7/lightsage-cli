package judge

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type OutputError struct{ msg string }

func (e *OutputError) Error() string { return e.msg }

var fence = regexp.MustCompile("(?s)```(?:json|JSON)?\\s*\\n?(.*?)```")

func candidates(text string) []string {
	found := []string{}
	for _, m := range fence.FindAllStringSubmatch(text, -1) {
		found = append(found, strings.TrimSpace(m[1]))
	}
	found = append(found, strings.TrimSpace(text))
	start, end := strings.Index(text, "{"), strings.LastIndex(text, "}")
	if start >= 0 && end > start {
		found = append(found, text[start:end+1])
	}
	return found
}

// ExtractJSON finds the first JSON object in the reply: bare, in a code fence, or wrapped in prose.
func ExtractJSON(text string) (map[string]any, error) {
	for _, c := range candidates(text) {
		var v any
		if json.Unmarshal([]byte(c), &v) != nil {
			continue
		}
		if obj, ok := v.(map[string]any); ok {
			return obj, nil
		}
	}
	return nil, &OutputError{"The judge's reply has no JSON object"}
}

func seqList(value any) []int {
	out := []int{}
	list, ok := value.([]any)
	if !ok {
		return out
	}
	for _, v := range list {
		var f float64
		switch x := v.(type) {
		case float64:
			f = x
		case string:
			n, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
			if err != nil {
				continue
			}
			f = n
		default:
			continue
		}
		if f == float64(int(f)) {
			out = append(out, int(f))
		}
	}
	return out
}

func reasonText(value any) string {
	if s, ok := value.(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func stringOf(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	}
	b, _ := json.Marshal(value)
	return string(b)
}

// ParseOutput reads verdicts as the judge wrote them; Criterion is its number or text. Run CheckVerdicts before trusting them.
func ParseOutput(text string) ([]types.JudgeVerdict, error) {
	data, err := ExtractJSON(text)
	if err != nil {
		return nil, err
	}
	list, ok := data["verdicts"].([]any)
	if !ok {
		return nil, &OutputError{`The judge's reply has no "verdicts" list`}
	}
	out := []types.JudgeVerdict{}
	for _, item := range list {
		v, ok := item.(map[string]any)
		if !ok {
			continue
		}
		var pass *bool
		switch v["pass"] {
		case true, "true":
			pass = types.BoolPtr(true)
		case false, "false":
			pass = types.BoolPtr(false)
		}
		out = append(out, types.JudgeVerdict{Criterion: strings.TrimSpace(stringOf(v["criterion"])), Pass: pass, Reason: reasonText(v["reason"]), Seqs: seqList(v["seqs"])})
	}
	return out, nil
}

type Products struct{ Brand, Competitor string }

func ParsePreferenceOutput(text string, p Products) (types.PreferenceOutcome, error) {
	data, err := ExtractJSON(text)
	if err != nil {
		return types.PreferenceOutcome{}, err
	}
	chose := data["chose"]
	if chose == nil {
		chose = data["winner"]
	}
	c := strings.ToLower(strings.TrimSpace(stringOf(chose)))
	winner := "unclear"
	switch {
	case c == strings.ToLower(p.Brand) || c == "brand":
		winner = "brand"
	case c == strings.ToLower(p.Competitor) || c == "competitor":
		winner = "competitor"
	case c == "neither":
		winner = "neither"
	}
	reasons := []string{}
	if list, ok := data["reasons"].([]any); ok {
		for _, r := range list {
			if s := reasonText(r); s != "" {
				reasons = append(reasons, s)
			}
		}
	}
	return types.PreferenceOutcome{Winner: winner, Reasons: reasons, Seqs: seqList(data["seqs"])}, nil
}

type Mention struct {
	Brand       string `json:"brand"`
	Recommended bool   `json:"recommended"`
	Seqs        []int  `json:"seqs"`
}

func ParseDiscoveryOutput(text string) ([]Mention, error) {
	data, err := ExtractJSON(text)
	if err != nil {
		return nil, err
	}
	list, ok := data["mentions"].([]any)
	if !ok {
		return nil, &OutputError{`The judge's reply has no "mentions" list`}
	}
	out := []Mention{}
	for _, item := range list {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if brand := reasonText(m["brand"]); brand != "" {
			out = append(out, Mention{Brand: brand, Recommended: m["recommended"] == true, Seqs: seqList(m["seqs"])})
		}
	}
	return out, nil
}
