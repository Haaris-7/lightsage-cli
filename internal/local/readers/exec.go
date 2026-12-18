package readers

import (
	"context"
	"fmt"
	"os"
	"time"
	"unicode"

	"github.com/lightsagehq/lightsage-cli/internal/local/proc"
)

var safeEnvKeys = []string{"PATH", "HOME", "USER", "LOGNAME", "TMPDIR", "SHELL", "SystemRoot", "PATHEXT", "NVM_DIR", "NPM_CONFIG_PREFIX"}

var quietEnv = map[string]string{
	"LANG": "C.UTF-8", "LC_ALL": "C.UTF-8", "TERM": "dumb", "PAGER": "cat", "MANPAGER": "cat", "GIT_PAGER": "cat",
	"NO_COLOR": "1", "FORCE_COLOR": "0", "CI": "1", "COLUMNS": "160", "DO_NOT_TRACK": "1", "NO_UPDATE_NOTIFIER": "1",
	"NPM_CONFIG_UPDATE_NOTIFIER": "false", "STRIPE_CLI_TELEMETRY_OPTOUT": "1", "NEXT_TELEMETRY_DISABLED": "1",
	"VERCEL_TELEMETRY_DISABLED": "1", "HOMEBREW_NO_ANALYTICS": "1",
}

// CleanEnv is the host env with nothing but what a shell needs, so no credentials reach the product;
// quiet, non-interactive and colorless.
func CleanEnv(getenv func(string) (string, bool), extra map[string]string) map[string]string {
	if getenv == nil {
		getenv = os.LookupEnv
	}
	out := map[string]string{}
	for _, k := range safeEnvKeys {
		if v, ok := getenv(k); ok {
			out[k] = v
		}
	}
	for k, v := range quietEnv {
		out[k] = v
	}
	for k, v := range extra {
		out[k] = v
	}
	return out
}

type HostExecOptions struct {
	Timeout  time.Duration
	MaxBytes int
	Dir      string
	Env      map[string]string
}

func EnvList(env map[string]string) []string {
	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, k+"="+v)
	}
	return out
}

// HostExec runs commands on this machine with stdin closed, a clean env, a timeout and an output cap.
// Each runs in its own process group, killed whole on timeout and once the command exits.
func HostExec(o HostExecOptions) Exec {
	if o.Timeout == 0 {
		o.Timeout = 15 * time.Second
	}
	if o.MaxBytes == 0 {
		o.MaxBytes = 64_000
	}
	if o.Env == nil {
		o.Env = CleanEnv(nil, nil)
	}
	return func(ctx context.Context, argv []string) ExecResult {
		if len(argv) == 0 {
			return ExecResult{Stderr: "empty command", Code: 127}
		}
		res, err := proc.Run(ctx, argv[0], argv[1:], EnvList(o.Env), proc.Options{Timeout: o.Timeout, MaxBytes: o.MaxBytes, Dir: o.Dir})
		if err != nil {
			return ExecResult{Stderr: err.Error(), Code: 127}
		}
		code := res.Code
		if res.Killed {
			code = -1
		}
		return ExecResult{Stdout: string(res.Stdout), Stderr: string(res.Stderr), Code: code}
	}
}

// SplitCommand splits a command line into words, honoring single and double quotes and backslashes. No shell expansion.
func SplitCommand(line string) ([]string, error) {
	words := []string{}
	var word []rune
	var quote rune
	started := false
	r := []rune(line)
	for i := 0; i < len(r); i++ {
		ch := r[i]
		switch {
		case quote != 0:
			if ch == quote {
				quote = 0
			} else if ch == '\\' && quote == '"' && i+1 < len(r) {
				i++
				word = append(word, r[i])
			} else {
				word = append(word, ch)
			}
		case ch == '"' || ch == '\'':
			quote = ch
			started = true
		case ch == '\\' && i+1 < len(r):
			i++
			word = append(word, r[i])
			started = true
		case unicode.IsSpace(ch):
			if started {
				words = append(words, string(word))
			}
			word = word[:0]
			started = false
		default:
			word = append(word, ch)
			started = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("Unclosed %c in: %s", quote, line)
	}
	if started {
		words = append(words, string(word))
	}
	return words, nil
}
