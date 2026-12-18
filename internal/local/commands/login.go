package commands

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/config"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

const (
	DefaultAppURL = "https://app.lightsage.com"
	apiKeyPage    = "/settings/api-key"
	loginTimeout  = 15 * time.Minute
)

var whitespace = regexp.MustCompile(`\s`)

func openBrowser(target string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		c = exec.Command("open", target)
	case "windows":
		c = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
	default:
		c = exec.Command("xdg-open", target)
	}
	return c.Start()
}

func appURL(env map[string]string) (*url.URL, error) {
	raw := strings.TrimSpace(env["LIGHTSAGE_APP_URL"])
	if raw == "" {
		raw = DefaultAppURL
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"))) {
		return nil, usageError("LIGHTSAGE_APP_URL must be an https URL")
	}
	return u, nil
}

// SaveAPIKey stores the key the way `lightsage auth login` does: in the OS keychain, else the config file.
func SaveAPIKey(key string) (string, error) {
	cfg := config.GetConfig()
	if cfg == nil {
		cfg = &config.Config{}
	}
	where := "the OS keychain"
	if config.StoreSecret("lightsage-api-key-auth", key, &cfg.Security.LightsageApiKeyAuth) != nil {
		where = config.GetConfigPath()
	}
	if err := config.SaveConfig(cfg); err != nil {
		return "", fmt.Errorf("failed to save configuration: %w", err)
	}
	return where, nil
}

type callbackBody struct {
	State  string `json:"state"`
	APIKey string `json:"api_key"`
}

// callbackHandler accepts a key the app posts back from the API key page, for this login's state only.
func callbackHandler(origin, state string, keys chan<- string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/callback" {
			http.NotFound(w, r)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != origin {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Methods", "POST")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Private-Network", "true")
		switch r.Method {
		case http.MethodOptions:
			w.WriteHeader(http.StatusNoContent)
			return
		case http.MethodPost:
		default:
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body callbackBody
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&body); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if subtle.ConstantTimeCompare([]byte(body.State), []byte(state)) != 1 || strings.TrimSpace(body.APIKey) == "" {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		select {
		case keys <- strings.TrimSpace(body.APIKey):
		default:
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
}

func readKey(d Deps, prompt io.Writer) (string, error) {
	if f, ok := d.Stdin.(*os.File); ok && d.StdinTTY {
		fmt.Fprint(prompt, "Paste your Lightsage API key: ")
		data, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(prompt)
		return strings.TrimSpace(string(data)), err
	}
	if d.StdinTTY {
		fmt.Fprint(prompt, "Paste your Lightsage API key: ")
	}
	line, err := bufio.NewReader(d.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

// browserLogin opens the app's API key page (which asks the user to sign up or sign in first) and
// takes the key from a paste, or from the page posting it to a local callback.
func browserLogin(cmd *cobra.Command, d Deps, save func(string) (string, error)) error {
	app, err := appURL(d.Env)
	if err != nil {
		return err
	}
	origin := app.Scheme + "://" + app.Host
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	state := hex.EncodeToString(raw)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return setupError("Couldn't listen for the browser on this machine: %s", err.Error())
	}
	keys := make(chan string, 2)
	server := &http.Server{Handler: callbackHandler(origin, state, keys), ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = server.Serve(ln) }()
	defer server.Close()

	page := *app
	page.Path = strings.TrimRight(page.Path, "/") + apiKeyPage
	page.RawQuery = url.Values{"cli_callback": {fmt.Sprintf("http://%s/callback", ln.Addr().String())}, "cli_state": {state}}.Encode()
	info(cmd, "Opening Lightsage to sign up or sign in: %s", page.String())
	info(cmd, "Create an API key there and paste it here. Local commands never need it.")
	if d.OpenBrowser != nil {
		if err := d.OpenBrowser(page.String()); err != nil {
			info(cmd, "Couldn't open a browser; open the link above yourself.")
		}
	}

	if f, ok := d.Stdin.(*os.File); ok && d.StdinTTY {
		if old, err := term.GetState(int(f.Fd())); err == nil {
			defer func() { _ = term.Restore(int(f.Fd()), old) }()
		}
	}
	pasted := make(chan error, 1)
	go func() {
		key, err := readKey(d, cmd.ErrOrStderr())
		if err == nil && key != "" {
			keys <- key
			return
		}
		if err == nil {
			err = io.EOF
		}
		pasted <- err
	}()

	ctx, cancel := context.WithTimeout(cmd.Context(), loginTimeout)
	defer cancel()
	var key string
	for key == "" {
		select {
		case key = <-keys:
		case err := <-pasted:
			if !errors.Is(err, io.EOF) {
				return err
			}
			pasted = nil
			if !d.StdinTTY {
				info(cmd, "Waiting for the browser…")
			}
		case <-ctx.Done():
			return setupError("No API key arrived. Run lightsage auth login --browser again, or pipe a key in")
		}
	}
	if whitespace.MatchString(key) {
		return usageError("That doesn't look like an API key: it has spaces or several lines")
	}
	where, err := save(key)
	if err != nil {
		return err
	}
	return emit(cmd, map[string]any{"saved": true, "where": where}, fmt.Sprintf("Saved your Lightsage API key to %s. Local commands never need it.", where))
}

// installLogin adds --browser to the existing `auth login`, keeping its key form and flags as they are.
func installLogin(root *cobra.Command, d *Deps) {
	for _, auth := range root.Commands() {
		if auth.Name() != "auth" {
			continue
		}
		for _, login := range auth.Commands() {
			if login.Name() != "login" {
				continue
			}
			login.Flags().Bool("browser", false, "open Lightsage to sign up or sign in, then paste the API key it shows")
			original := login.RunE
			login.RunE = func(cmd *cobra.Command, args []string) error {
				if browser, _ := cmd.Flags().GetBool("browser"); browser {
					save := d.SaveAPIKey
					if save == nil {
						save = SaveAPIKey
					}
					return render(cmd, browserLogin(cmd, *d, save))
				}
				return original(cmd, args)
			}
		}
	}
}
