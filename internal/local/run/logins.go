package run

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/store"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

// LoginMargin is how long past a run's timeout a login must stay valid.
const LoginMargin = 120 * time.Second

var RefreshHelp = map[types.Harness]string{
	types.ClaudeCode: "Open `claude` once to refresh it, or run `claude setup-token` and set CLAUDE_CODE_OAUTH_TOKEN",
	types.Codex:      "Open `codex` once to refresh it",
	types.OpenCode:   "Open `opencode` once to refresh it",
	types.Pi:         "Open `pi` once to refresh it",
}

type LoginExpiredError struct{ msg string }

func (e *LoginExpiredError) Error() string { return e.msg }

func inMinutes(ms int64) string {
	m := int(math.Round(float64(ms) / 60_000))
	if m <= 0 {
		return "now"
	}
	return fmt.Sprintf("in %d minute%s", m, plural(m))
}

// LoginProblem says what to tell the user when the login expires before a run of seconds could
// finish, or "" when it won't. Times are Unix milliseconds.
func LoginProblem(h types.Harness, label string, expiresAt *int64, seconds float64, now int64) string {
	if expiresAt == nil {
		return ""
	}
	left := *expiresAt - now
	if float64(left) >= (seconds+LoginMargin.Seconds())*1000 {
		return ""
	}
	when := "expires " + inMinutes(left) + ", before the run could finish"
	if left <= 0 {
		when = "has expired"
	}
	return fmt.Sprintf("Your %s login %s. %s, then try again.", label, when, RefreshHelp[h])
}

func AssertLoginFresh(h types.Harness, label string, c *types.AgentCredentials, seconds float64, now int64) error {
	if p := LoginProblem(h, label, c.ExpiresAt, seconds, now); p != "" {
		return &LoginExpiredError{p}
	}
	return nil
}

var (
	locksMu sync.Mutex
	locks   = map[string]*sync.Mutex{}
)

// LockFile holds file's lock, in this process and across processes, until the returned function is called.
func LockFile(file string) func() {
	key := resolveLink(file)
	locksMu.Lock()
	l, ok := locks[key]
	if !ok {
		l = &sync.Mutex{}
		locks[key] = l
	}
	locksMu.Unlock()
	l.Lock()
	unlock := lockOS(filepath.Join(filepath.Dir(key), "."+filepath.Base(key)+".lightsage-lock"))
	var once sync.Once
	return func() {
		once.Do(func() {
			unlock()
			l.Unlock()
		})
	}
}

// resolveLink follows file's symlinks, even to a target that doesn't exist yet.
func resolveLink(file string) string {
	path, err := filepath.Abs(file)
	if err != nil {
		path = file
	}
	for range 40 {
		info, err := os.Lstat(path)
		if err != nil || info.Mode()&os.ModeSymlink == 0 {
			break
		}
		target, err := os.Readlink(path)
		if err != nil {
			break
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(path), target)
		}
		path = filepath.Clean(target)
	}
	return path
}

func withLock[T any](file string, work func() (T, error)) (T, error) {
	release := LockFile(file)
	defer release()
	return work()
}

// WriteFileAtomic replaces file with data, mode 600, through a temp file and a rename. A symlinked
// file keeps its link: the data goes to the link's target.
func WriteFileAtomic(file string, data string) error {
	file = resolveLink(file)
	if err := store.WriteAtomic(file, []byte(data), 0o600); err != nil {
		return err
	}
	return os.Chmod(file, 0o600)
}

// LoginNotSavedError says a login the agent may have refreshed in its box didn't make it back to the host.
type LoginNotSavedError struct{ msg string }

func (e *LoginNotSavedError) Error() string { return e.msg }

type LoginCheckout struct {
	// Data is the host file's contents now, to copy into the box.
	Data    string
	checkin func(after *string) error
}

// Checkin saves the box's copy back to the host when the agent refreshed it, then lets other runs use
// the file. after is nil when the box's copy couldn't be read. It returns a *LoginNotSavedError when a
// refreshed login may be lost, so the user can sign in again.
func (c *LoginCheckout) Checkin(after *string) error { return c.checkin(after) }

func NowMs() int64 { return time.Now().UnixMilli() }

// CheckoutLogin reads a refreshable login file fresh from the host for one run. It stops when the
// token expires within the run. When the file doesn't say when it expires, runs that share it go one
// at a time, so two boxes never refresh the same single-use token.
func CheckoutLogin(login *types.RefreshableLogin, h types.Harness, label string, seconds float64, now func() int64) (*LoginCheckout, error) {
	if now == nil {
		now = NowMs
	}
	read := func() (string, error) {
		b, err := os.ReadFile(login.HostPath)
		return string(b), err
	}
	first, err := withLock(login.HostPath, read)
	if err != nil {
		return nil, err
	}
	expiry := login.Expiry(first)
	if p := LoginProblem(h, label, expiry, seconds, now()); p != "" {
		return nil, &LoginExpiredError{p}
	}
	var exclusive func()
	before := first
	if expiry == nil {
		exclusive = LockFile(login.HostPath)
		if before, err = read(); err != nil {
			exclusive()
			return nil, err
		}
	}
	boxData := before
	if login.ToBox != nil {
		boxData = login.ToBox(before)
	}
	var once sync.Once
	var result error
	return &LoginCheckout{Data: boxData, checkin: func(after *string) error {
		once.Do(func() {
			save := func() (struct{}, error) {
				if after == nil {
					return struct{}{}, &LoginNotSavedError{fmt.Sprintf("Warning: couldn't read the %s login back from its container, so a login it refreshed may be lost. If %s says you're signed out, sign in to it again.", label, label)}
				}
				if *after == boxData || strings.TrimSpace(*after) == "" || !json.Valid([]byte(*after)) {
					return struct{}{}, nil
				}
				current, err := read()
				if err != nil || current != before {
					return struct{}{}, &LoginNotSavedError{fmt.Sprintf("Warning: %s refreshed its login during the run, but %s changed meanwhile, so the refreshed login wasn't saved. Sign in to %s again before your next run.", label, login.HostPath, label)}
				}
				next := *after
				if login.FromBox != nil {
					next = login.FromBox(*after, current)
				}
				if next == current || !json.Valid([]byte(next)) {
					return struct{}{}, nil
				}
				if err := WriteFileAtomic(login.HostPath, next); err != nil {
					return struct{}{}, &LoginNotSavedError{fmt.Sprintf("Warning: couldn't save the %s login it refreshed during the run to %s (%v). Sign in to %s again before your next run.", label, login.HostPath, err, label)}
				}
				return struct{}{}, nil
			}
			if exclusive != nil {
				defer exclusive()
				_, result = save()
				return
			}
			_, result = withLock(login.HostPath, save)
		})
		return result
	}}, nil
}
