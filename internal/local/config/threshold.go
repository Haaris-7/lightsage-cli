package config

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

var thresholdPattern = regexp.MustCompile(`^\s*(discovery|preference|experience)\s*>\s*(\d+(?:\.\d+)?)\s*(%?)\s*$`)

// ParseThreshold reads a --fail-on value: `experience>0` fails on more than 0 misses, `discovery>20%` on
// more than 20% of runs missing.
func ParseThreshold(value string) (types.RunKind, types.Threshold, error) {
	m := thresholdPattern.FindStringSubmatch(strings.ToLower(value))
	if m == nil {
		return "", types.Threshold{}, fmt.Errorf("%q isn't a threshold. Use <score>><misses> or <score>><percent>%%, e.g. experience>0 or discovery>20%%", value)
	}
	n, _ := strconv.ParseFloat(m[2], 64)
	return types.RunKind(m[1]), types.Threshold{Value: n, Percent: m[3] == "%"}, nil
}

// ParseThresholds reads several --fail-on values; later ones for the same score win.
func ParseThresholds(values []string) (types.Thresholds, error) {
	out := types.Thresholds{}
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			if strings.TrimSpace(part) == "" {
				continue
			}
			kind, t, err := ParseThreshold(part)
			if err != nil {
				return nil, err
			}
			out[kind] = t
		}
	}
	return out, nil
}

// Failed lists the thresholds a scorecard breaks, as messages.
func Failed(t types.Thresholds, scores map[types.RunKind]types.ScoreCount) []string {
	out := []string{}
	for _, kind := range types.RunKinds {
		limit, ok := t[kind]
		if !ok {
			continue
		}
		s := scores[kind]
		if limit.Percent {
			if s.Total == 0 {
				continue
			}
			pct := float64(s.Misses) * 100 / float64(s.Total)
			if pct > limit.Value {
				out = append(out, fmt.Sprintf("%s: %.0f%% of runs missed (limit %g%%)", kind, pct, limit.Value))
			}
		} else if float64(s.Misses) > limit.Value {
			noun := "misses"
			if s.Misses == 1 {
				noun = "miss"
			}
			out = append(out, fmt.Sprintf("%s: %d %s (limit %g)", kind, s.Misses, noun, limit.Value))
		}
	}
	return out
}
