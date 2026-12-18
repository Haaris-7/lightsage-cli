package agents

import (
	"encoding/json"
	"path/filepath"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

// CodexAuthFile is where Codex keeps its login: $CODEX_HOME/auth.json, else ~/.codex/auth.json.
func CodexAuthFile(host types.HostEnv) string {
	codexHome := envValue(host, "CODEX_HOME")
	if codexHome == "" {
		codexHome = filepath.Join(host.Home, ".codex")
	}
	return filepath.Join(codexHome, "auth.json")
}

// ChatGPTEntry turns the ChatGPT login in a Codex auth.json into the OAuth entry OpenCode and Pi keep
// in their auth.json: access and refresh tokens, expires (ms, the access token's exp) and accountId.
func ChatGPTEntry(codexAuth string) map[string]any {
	tokens, _ := parseObject(codexAuth)["tokens"].(map[string]any)
	access, _ := tokens["access_token"].(string)
	refresh, _ := tokens["refresh_token"].(string)
	if access == "" || refresh == "" {
		return nil
	}
	entry := map[string]any{"type": "oauth", "access": access, "refresh": refresh, "expires": int64(0)}
	if exp := JWTExpiry(access); exp != nil {
		entry["expires"] = *exp
	}
	if id, _ := tokens["account_id"].(string); id != "" {
		entry["accountId"] = id
	}
	return entry
}

// CodexWithChatGPT writes a refreshed OpenCode or Pi ChatGPT entry back into a Codex auth.json, keeping
// everything else; it returns codexAuth unchanged when the tokens are the same.
func CodexWithChatGPT(codexAuth string, entry map[string]any, now time.Time) string {
	j := parseObject(codexAuth)
	tokens, ok := j["tokens"].(map[string]any)
	access, _ := entry["access"].(string)
	refresh, _ := entry["refresh"].(string)
	if !ok || access == "" || refresh == "" || access == tokens["access_token"] && refresh == tokens["refresh_token"] {
		return codexAuth
	}
	tokens["access_token"], tokens["refresh_token"] = access, refresh
	if id, _ := entry["accountId"].(string); id != "" {
		tokens["account_id"] = id
	}
	j["last_refresh"] = now.UTC().Format(time.RFC3339Nano)
	return mustJSON(j)
}

// chatgptLogin is a RefreshableLogin on the Codex auth file that puts its ChatGPT login into an OpenCode or
// Pi auth.json under provider, next to static, and saves refreshed tokens back to the Codex file.
func chatgptLogin(codexFile, boxPath, provider string, static map[string]any) *types.RefreshableLogin {
	return &types.RefreshableLogin{
		HostPath: codexFile,
		BoxPath:  boxPath,
		Expiry:   CodexExpiry,
		ToBox: func(host string) string {
			out := map[string]any{}
			for k, v := range static {
				out[k] = v
			}
			if e := ChatGPTEntry(host); e != nil {
				out[provider] = e
			}
			return mustJSON(out)
		},
		FromBox: func(box, host string) string {
			entry, _ := parseObject(box)[provider].(map[string]any)
			return CodexWithChatGPT(host, entry, time.Now())
		},
	}
}

func isSubscription(provider string, entry any) bool {
	m, _ := entry.(map[string]any)
	return provider == "anthropic" && m["type"] == "oauth"
}

// withoutSubscription drops a Claude subscription login from an OpenCode or Pi auth.json: Anthropic
// allows it only in Claude Code.
func withoutSubscription(text string) string {
	j := parseObject(text)
	out := map[string]any{}
	for k, v := range j {
		if !isSubscription(k, v) {
			out[k] = v
		}
	}
	return mustJSON(out)
}

// withBoxEntries puts the entries of the box's auth.json over the host's, keeping the host's Claude
// subscription login, which never went into the box.
func withBoxEntries(box, host string) string {
	h := parseObject(host)
	if h == nil {
		h = map[string]any{}
	}
	b := parseObject(box)
	for k, v := range b {
		if !isSubscription(k, h[k]) {
			h[k] = v
		}
	}
	for k, v := range h {
		if _, ok := b[k]; !ok && !isSubscription(k, v) {
			delete(h, k)
		}
	}
	data, _ := json.Marshal(h)
	if string(data) == string(mustCompact(host)) {
		return host
	}
	return mustJSON(h)
}

func mustCompact(text string) []byte {
	var v any
	if json.Unmarshal([]byte(text), &v) != nil {
		return nil
	}
	data, _ := json.Marshal(v)
	return data
}
