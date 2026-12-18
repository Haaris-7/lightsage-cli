package hosted

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/lightsagehq/lightsage-cli/internal/local/redact"
)

const DefaultAPIURL = "https://api.lightsage.com"

type Error struct {
	msg string
	// Config is set when lightsage.yaml names something Lightsage doesn't have, such as a brand domain.
	Config bool
}

func (e *Error) Error() string { return e.msg }

func errorf(format string, a ...any) error { return &Error{msg: fmt.Sprintf(format, a...)} }

type Deps struct {
	// APIKey is the hosted API key the CLI already resolves for `lightsage auth login`: flag, env, keychain or config file.
	APIKey string
	// APIURL overrides the hosted API, from --server-url or LIGHTSAGE_API_URL.
	APIURL  string
	Version string
	HTTP    *http.Client
}

// Uploaded is what the API returns for an uploaded session.
type Uploaded struct {
	ID             string `json:"id"`
	SessionID      string `json:"session_id"`
	HasTranscripts bool   `json:"has_transcripts"`
}

// APIURL checks the API base; plain http goes only to this machine, so the key isn't sent in the clear.
func APIURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = DefaultAPIURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", errorf("LIGHTSAGE_API_URL isn't a URL: %s", raw)
	}
	host := u.Hostname()
	local := host == "localhost" || host == "127.0.0.1" || host == "::1"
	if u.Scheme != "https" && !(u.Scheme == "http" && local) {
		return "", errorf("LIGHTSAGE_API_URL must use https (plain http only for localhost)")
	}
	return strings.TrimRight(u.String(), "/"), nil
}

func errorDetail(body []byte) string {
	var parsed struct {
		Detail any `json:"detail"`
	}
	if json.Unmarshal(body, &parsed) != nil {
		return ""
	}
	switch d := parsed.Detail.(type) {
	case string:
		return d
	case []any:
		if len(d) == 0 {
			return ""
		}
		first, _ := d[0].(map[string]any)
		msg, _ := first["msg"].(string)
		if msg == "" {
			return ""
		}
		loc := []string{}
		if list, ok := first["loc"].([]any); ok && len(list) > 1 {
			for _, l := range list[1:] {
				loc = append(loc, fmt.Sprint(l))
			}
		}
		where := strings.Join(loc, ".")
		if where == "" {
			where = "request"
		}
		return where + ": " + msg
	}
	return ""
}

// UploadLocalRun posts to /v2/local-runs. It returns the saved run and whether it was new (201) rather than replaced (200).
func UploadLocalRun(ctx context.Context, upload Upload, deps Deps) (Uploaded, bool, error) {
	key := strings.TrimSpace(deps.APIKey)
	if key == "" {
		return Uploaded{}, false, errorf("Uploading needs a Lightsage API key. Run `lightsage auth login` first, or set LIGHTSAGE_API_KEY")
	}
	base, err := APIURL(deps.APIURL)
	if err != nil {
		return Uploaded{}, false, err
	}
	body, err := json.Marshal(upload)
	if err != nil {
		return Uploaded{}, false, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/v2/local-runs", bytes.NewReader(body))
	if err != nil {
		return Uploaded{}, false, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "lightsage-cli/"+deps.Version)
	req.Header.Set("X-Lightsage-Api-Key", key)
	client := deps.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return Uploaded{}, false, errorf("Couldn't reach Lightsage at %s: %s", base, redact.String(err.Error(), []string{key}))
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		return Uploaded{}, false, errorf("Lightsage didn't accept your API key. Run `lightsage auth login` with a current key from app.lightsage.com, Settings > API keys")
	case resp.StatusCode == http.StatusForbidden:
		return Uploaded{}, false, errorf("Your Lightsage API key can't upload results: give it write access, or use another key")
	case resp.StatusCode == http.StatusNotFound && errorDetail(data) != "":
		return Uploaded{}, false, &Error{msg: redact.String(errorDetail(data), []string{key}), Config: true}
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		detail := errorDetail(data)
		if detail != "" {
			detail = ": " + redact.String(detail, []string{key})
		}
		return Uploaded{}, false, errorf("Lightsage refused the upload (%d)%s", resp.StatusCode, detail)
	}
	var out Uploaded
	if err := json.Unmarshal(data, &out); err != nil {
		return Uploaded{}, false, errorf("Lightsage sent an unreadable reply: %s", err)
	}
	return out, resp.StatusCode == http.StatusCreated, nil
}
