package agents

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"
)

// CodexRefreshAfter is how old Codex lets ChatGPT tokens get before it refreshes them, whatever the access token's expiry.
const CodexRefreshAfter = 8 * 24 * time.Hour

func slicesSort(keys []string) { sort.Strings(keys) }

// JWTExpiry returns a JWT's exp in ms since epoch.
func JWTExpiry(token any) *int64 {
	s, ok := token.(string)
	if !ok {
		return nil
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || parts[1] == "" {
		return nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return nil
	}
	var payload struct {
		Exp *float64 `json:"exp"`
	}
	if json.Unmarshal(raw, &payload) != nil || payload.Exp == nil || math.IsInf(*payload.Exp, 0) {
		return nil
	}
	ms := int64(*payload.Exp * 1000)
	return &ms
}

func CodexHasTokens(text string) bool {
	_, ok := parseObject(text)["tokens"].(map[string]any)
	return ok
}

func CodexExpiry(text string) *int64 {
	j := parseObject(text)
	tokens, ok := j["tokens"].(map[string]any)
	if !ok {
		return nil
	}
	var known []int64
	if access := JWTExpiry(tokens["access_token"]); access != nil {
		known = append(known, *access)
	}
	if last, ok := j["last_refresh"].(string); ok {
		if t, err := time.Parse(time.RFC3339Nano, last); err == nil {
			known = append(known, t.Add(CodexRefreshAfter).UnixMilli())
		}
	}
	if len(known) == 0 {
		return nil
	}
	min := known[0]
	for _, v := range known[1:] {
		if v < min {
			min = v
		}
	}
	return &min
}

func oauthEntries(text string) map[string]map[string]any {
	out := map[string]map[string]any{}
	for k, v := range parseObject(text) {
		if m, ok := v.(map[string]any); ok && m["type"] == "oauth" {
			out[k] = m
		}
	}
	return out
}

// HasOAuthEntries says whether an OpenCode or Pi auth.json holds OAuth logins, which refresh in place.
func HasOAuthEntries(text string) bool { return len(oauthEntries(text)) > 0 }

// OAuthEntriesExpiry is the earliest `expires` (ms) of the OAuth logins in an OpenCode or Pi auth.json;
// nil when one doesn't say.
func OAuthEntriesExpiry(text string) *int64 {
	entries := oauthEntries(text)
	if len(entries) == 0 {
		return nil
	}
	earliest := int64(math.MaxInt64)
	for _, e := range entries {
		f, ok := e["expires"].(float64)
		if !ok || math.IsInf(f, 0) || math.IsNaN(f) {
			return nil
		}
		if int64(f) < earliest {
			earliest = int64(f)
		}
	}
	return &earliest
}
