package run

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/agents"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

const loginNow = int64(1_000_000_000_000)

func authJSON(expires *int64, refresh string) string {
	if refresh == "" {
		refresh = "rt-1"
	}
	exp := ""
	if expires != nil {
		exp = fmt.Sprintf(`,"expires":%d`, *expires)
	}
	return fmt.Sprintf(`{"anthropic":{"type":"oauth","access":"at","refresh":%q%s}}`, refresh, exp)
}

func at(ms int64) *int64 { return &ms }

func loginFile(t *testing.T) (string, *types.RefreshableLogin) {
	file := filepath.Join(t.TempDir(), "auth.json")
	return file, &types.RefreshableLogin{HostPath: file, BoxPath: "/home/node/auth.json", Expiry: agents.OAuthEntriesExpiry}
}

func fixedNow() int64 { return loginNow }

func read(t *testing.T, file string) string {
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func write(t *testing.T, file, data string) {
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoginProblem(t *testing.T) {
	tests := []struct {
		name    string
		h       types.Harness
		label   string
		expires *int64
		want    string
	}{
		{"plenty of time", types.Codex, "Codex", at(loginNow + 3_600_000), ""},
		{"unknown expiry", types.Codex, "Codex", nil, ""},
		{"too soon", types.Codex, "Codex", at(loginNow + 300_000), "Your Codex login expires in 5 minutes, before the run could finish. Open `codex` once to refresh it, then try again."},
		{"expired", types.ClaudeCode, "Claude Code", at(loginNow - 1), "Your Claude Code login has expired. Open `claude` once to refresh it, or run `claude setup-token` and set CLAUDE_CODE_OAUTH_TOKEN, then try again."},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := LoginProblem(tt.h, tt.label, tt.expires, 600, loginNow); got != tt.want {
				t.Errorf("got %q", got)
			}
		})
	}
}

func TestWriteFileAtomic(t *testing.T) {
	file, _ := loginFile(t)
	write(t, file, "old")
	if err := WriteFileAtomic(file, "new"); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(file)
	entries, _ := os.ReadDir(filepath.Dir(file))
	if read(t, file) != "new" || info.Mode().Perm() != 0o600 || len(entries) != 1 {
		t.Errorf("mode=%v entries=%d", info.Mode().Perm(), len(entries))
	}
}

func TestCheckoutStopsWhenTheTokenExpiresDuringTheRun(t *testing.T) {
	file, login := loginFile(t)
	write(t, file, authJSON(at(loginNow+60_000), ""))
	_, err := CheckoutLogin(login, types.OpenCode, "OpenCode", 600, fixedNow)
	var expired *LoginExpiredError
	if !errors.As(err, &expired) {
		t.Errorf("err = %v", err)
	}
}

func TestCheckinSavesARefreshedToken(t *testing.T) {
	file, login := loginFile(t)
	day := int64(86_400_000)
	write(t, file, authJSON(at(loginNow+day), ""))
	c, err := CheckoutLogin(login, types.OpenCode, "OpenCode", 600, fixedNow)
	if err != nil || c.Data != authJSON(at(loginNow+day), "") {
		t.Fatalf("checkout = %+v, %v", c, err)
	}
	after := authJSON(at(loginNow+2*day), "rt-2")
	if err := c.Checkin(&after); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(file)
	if read(t, file) != after || info.Mode().Perm() != 0o600 {
		t.Errorf("host = %s mode %v", read(t, file), info.Mode().Perm())
	}
}

func TestCheckinLeavesTheHostFileAlone(t *testing.T) {
	file, login := loginFile(t)
	day := int64(86_400_000)
	original := authJSON(at(loginNow+day), "")
	write(t, file, original)

	same, _ := CheckoutLogin(login, types.Pi, "Pi", 600, fixedNow)
	_ = same.Checkin(&original)
	broken, _ := CheckoutLogin(login, types.Pi, "Pi", 600, fixedNow)
	bad := "{not json"
	_ = broken.Checkin(&bad)
	if read(t, file) != original {
		t.Errorf("host changed: %s", read(t, file))
	}

	raced, _ := CheckoutLogin(login, types.Pi, "Pi", 600, fixedNow)
	hostNew := authJSON(at(loginNow+3*day), "rt-host")
	write(t, file, hostNew)
	boxNew := authJSON(at(loginNow+2*day), "rt-box")
	_ = raced.Checkin(&boxNew)
	if read(t, file) != hostNew {
		t.Errorf("host = %s", read(t, file))
	}
}

func TestSharedLoginsRunOneAtATimeWhenExpiryIsUnknown(t *testing.T) {
	file, login := loginFile(t)
	write(t, file, authJSON(at(loginNow+86_400_000), ""))
	a, _ := CheckoutLogin(login, types.Pi, "Pi", 600, fixedNow)
	b, _ := CheckoutLogin(login, types.Pi, "Pi", 600, fixedNow)
	_ = a.Checkin(nil)
	_ = b.Checkin(nil)

	write(t, file, authJSON(nil, ""))
	first, err := CheckoutLogin(login, types.Pi, "Pi", 600, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	second := make(chan *LoginCheckout)
	go func() {
		c, _ := CheckoutLogin(login, types.Pi, "Pi", 600, fixedNow)
		second <- c
	}()
	select {
	case <-second:
		t.Fatal("the second checkout started while the first held the login")
	case <-time.After(30 * time.Millisecond):
	}
	refreshed := authJSON(nil, "rt-2")
	_ = first.Checkin(&refreshed)
	next := <-second
	if next.Data != refreshed {
		t.Errorf("second got %s", next.Data)
	}
	_ = next.Checkin(nil)
}

func TestCheckinWarnsWhenTheBoxCopyIsUnreadable(t *testing.T) {
	file, login := loginFile(t)
	write(t, file, authJSON(at(loginNow+86_400_000), ""))
	c, _ := CheckoutLogin(login, types.OpenCode, "OpenCode", 600, fixedNow)
	var notSaved *LoginNotSavedError
	if err := c.Checkin(nil); !errors.As(err, &notSaved) || !strings.Contains(err.Error(), "sign in to it again") {
		t.Errorf("err = %v", err)
	}
}

func TestCheckinWritesThroughASymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir := t.TempDir()
	target := filepath.Join(dir, "dotfiles", "auth.json")
	_ = os.MkdirAll(filepath.Dir(target), 0o700)
	write(t, target, authJSON(at(loginNow+86_400_000), ""))
	link := filepath.Join(dir, "auth.json")
	if err := os.Symlink(filepath.Join("dotfiles", "auth.json"), link); err != nil {
		t.Fatal(err)
	}
	login := &types.RefreshableLogin{HostPath: link, BoxPath: "/home/node/auth.json", Expiry: agents.OAuthEntriesExpiry}
	c, err := CheckoutLogin(login, types.OpenCode, "OpenCode", 600, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	after := authJSON(at(loginNow+2*86_400_000), "rt-2")
	if err := c.Checkin(&after); err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("the link was replaced: %v %v", info, err)
	}
	if read(t, target) != after {
		t.Errorf("target = %s", read(t, target))
	}
}

func TestLockFileLocksAcrossProcesses(t *testing.T) {
	if file := os.Getenv("LIGHTSAGE_TEST_HOLD_LOCK"); file != "" {
		release := LockFile(file)
		fmt.Println("locked")
		_, _ = io.ReadAll(os.Stdin)
		release()
		return
	}
	if runtime.GOOS == "windows" {
		t.Skip("covered on Unix")
	}
	file := filepath.Join(t.TempDir(), "auth.json")
	child := exec.Command(os.Args[0], "-test.run=^TestLockFileLocksAcrossProcesses$")
	child.Env = append(os.Environ(), "LIGHTSAGE_TEST_HOLD_LOCK="+file)
	stdin, _ := child.StdinPipe()
	stdout, _ := child.StdoutPipe()
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil || line != "locked\n" {
		t.Fatalf("child said %q: %v", line, err)
	}
	got := make(chan func())
	go func() { got <- LockFile(file) }()
	select {
	case <-got:
		t.Fatal("took the lock while another process held it")
	case <-time.After(100 * time.Millisecond):
	}
	_ = stdin.Close()
	select {
	case release := <-got:
		release()
	case <-time.After(5 * time.Second):
		t.Fatal("never got the lock after the other process let go")
	}
	_ = child.Wait()
}

func TestLockFileHandsOverInOrder(t *testing.T) {
	file := filepath.Join(t.TempDir(), "lock")
	order := make(chan int, 2)
	release := LockFile(file)
	done := make(chan struct{})
	go func() {
		r := LockFile(file)
		order <- 2
		r()
		close(done)
	}()
	time.Sleep(10 * time.Millisecond)
	order <- 1
	release()
	<-done
	close(order)
	got := []string{}
	for n := range order {
		got = append(got, fmt.Sprint(n))
	}
	if strings.Join(got, ",") != "1,2" {
		t.Errorf("order = %v", got)
	}
}

func TestCheckinSavesAPiChatGPTRefreshToTheCodexLogin(t *testing.T) {
	home := t.TempDir()
	codexFile := filepath.Join(home, ".codex", "auth.json")
	if err := os.MkdirAll(filepath.Dir(codexFile), 0o700); err != nil {
		t.Fatal(err)
	}
	payload := base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf(`{"exp":%d}`, (loginNow+86_400_000)/1000)))
	codex := fmt.Sprintf(`{"OPENAI_API_KEY":null,"last_refresh":"2001-09-09T00:00:00Z","tokens":{"access_token":"h.%s.s","account_id":"acct-fake","id_token":"id-fake","refresh_token":"rt-1"}}`, payload)
	write(t, codexFile, codex)
	creds, _ := agents.Drivers[types.Pi].FindCredentials(context.Background(), types.HostEnv{Home: home, Env: map[string]string{}})
	gpt := types.CredentialsFor(creds, "gpt-6-1-terra")
	c, err := CheckoutLogin(gpt.Login, types.Pi, "Pi", 600, fixedNow)
	if err != nil || !strings.Contains(c.Data, `"openai-codex"`) || !strings.Contains(c.Data, `"rt-1"`) {
		t.Fatalf("checkout = %+v, %v", c, err)
	}
	after := strings.ReplaceAll(c.Data, "rt-1", "rt-2")
	if err := c.Checkin(&after); err != nil {
		t.Fatal(err)
	}
	var saved map[string]any
	if err := json.Unmarshal([]byte(read(t, codexFile)), &saved); err != nil {
		t.Fatal(err)
	}
	tokens := saved["tokens"].(map[string]any)
	if tokens["refresh_token"] != "rt-2" || tokens["id_token"] != "id-fake" || saved["last_refresh"] == "2001-09-09T00:00:00Z" {
		t.Fatal(saved)
	}
}
