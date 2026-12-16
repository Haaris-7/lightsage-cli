package commands

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/lightsagehq/cli/internal/local/agents"
	"github.com/lightsagehq/cli/internal/local/testutil"
	"github.com/lightsagehq/cli/internal/local/types"
)

func doctorJSON(t *testing.T, r result) doctorReport {
	t.Helper()
	var rep doctorReport
	if err := json.Unmarshal([]byte(r.out), &rep); err != nil {
		t.Fatalf("%v: %s", err, r.out)
	}
	return rep
}

func check(rep doctorReport, name string, agent types.Harness) doctorCheck {
	for _, c := range rep.Checks {
		if c.Name == name && c.Agent == agent {
			return c
		}
	}
	return doctorCheck{}
}

func TestDoctorReady(t *testing.T) {
	h := newHarness(t)
	r := h.run("doctor", "-o", "json")
	rep := doctorJSON(t, r)
	if r.code != 0 || !rep.OK {
		t.Fatalf("%+v", r)
	}
	for _, want := range []struct {
		name, status string
		agent        types.Harness
	}{{"docker", statusOK, ""}, {"image", statusOK, ""}, {"agent", statusOK, types.ClaudeCode}, {"agent", statusSkipped, types.Codex}} {
		if c := check(rep, want.name, want.agent); c.Status != want.status {
			t.Errorf("%s %s = %+v", want.name, want.agent, c)
		}
	}
	if len(h.runner.Created()) != 0 {
		t.Error("doctor started a container without --test-run")
	}
	if text := h.run("doctor"); !strings.Contains(text.out, "Ready to run: lightsage check") || !strings.Contains(text.out, "✓ docker") {
		t.Errorf("text = %s", text.out)
	}
}

func TestDoctorDockerAndImage(t *testing.T) {
	h := newHarness(t)
	h.runner.Unavailable = "Docker is installed but not running. Start Docker Desktop and try again."
	r := h.run("doctor", "-o", "json")
	rep := doctorJSON(t, r)
	if r.code != ExitSetup || rep.OK || check(rep, "docker", "").Status != statusMissing || check(rep, "image", "").Status != statusSkipped {
		t.Errorf("no docker: %+v", r)
	}
	if !strings.Contains(check(rep, "docker", "").Fix, "colima start") {
		t.Errorf("fix = %+v", check(rep, "docker", ""))
	}

	h = newHarness(t)
	h.runner.MissingImage = true
	r = h.run("doctor", "-o", "json")
	rep = doctorJSON(t, r)
	if r.code != ExitSetup || check(rep, "image", "").Fix != "docker pull img" {
		t.Errorf("no image: %+v", r)
	}
}

func TestDoctorRefusesAClaudeSubscription(t *testing.T) {
	h := newHarness(t)
	sub := &types.AgentCredentials{Source: "macOS Keychain (Claude Code-credentials)", Env: map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "t"}, Logins: []string{"claude-subscription"}}
	h.deps.Detect = func(context.Context) []agents.Detected {
		return []agents.Detected{{Harness: types.ClaudeCode, Driver: agents.Drivers[types.ClaudeCode], Credentials: sub}}
	}
	r := h.run("doctor", "--agents", "claude-code", "-o", "json")
	rep := doctorJSON(t, r)
	c := check(rep, "agent", types.ClaudeCode)
	if r.code != ExitSetup || c.Status != statusNotAllowed || !strings.Contains(c.Fix, "ANTHROPIC_API_KEY") {
		t.Errorf("%+v", r)
	}

	key := &types.AgentCredentials{Source: "ANTHROPIC_API_KEY", Env: map[string]string{"ANTHROPIC_API_KEY": "k"}, Logins: []string{"anthropic-key"}}
	h.deps.Detect = func(context.Context) []agents.Detected {
		return []agents.Detected{{Harness: types.ClaudeCode, Driver: agents.Drivers[types.ClaudeCode], Credentials: key}}
	}
	if r = h.run("doctor", "--agents", "claude-code", "-o", "json"); r.code != 0 {
		t.Errorf("api key: %+v", r)
	}
}

func TestDoctorNamedAgentsMustAllBeReady(t *testing.T) {
	h := newHarness(t)
	r := h.run("doctor", "--agents", "claude-code,codex", "-o", "json")
	rep := doctorJSON(t, r)
	c := check(rep, "agent", types.Codex)
	if r.code != ExitSetup || c.Status != statusMissing || !strings.Contains(c.Fix, "codex login") {
		t.Errorf("%+v", r)
	}
	if r := h.run("doctor", "--agents", "cursor"); r.code != ExitUsage {
		t.Errorf("unknown agent: %+v", r)
	}

	expired := int64(1)
	creds := testutil.FakeCredentials()
	creds.ExpiresAt = &expired
	driver := agents.Drivers[types.Codex]
	h.deps.Detect = func(context.Context) []agents.Detected {
		return []agents.Detected{{Harness: types.Codex, Driver: driver, Credentials: creds}}
	}
	rep = doctorJSON(t, h.run("doctor", "--agents", "codex", "-o", "json"))
	if c := check(rep, "agent", types.Codex); c.Status != statusExpired {
		t.Errorf("expired: %+v", c)
	}
}

func TestDoctorTestRun(t *testing.T) {
	h := newHarness(t)
	h.answer = "OK"
	r := h.run("doctor", "--test-run", "-o", "json")
	rep := doctorJSON(t, r)
	if r.code != 0 || check(rep, "test_run", types.ClaudeCode).Status != statusOK || len(h.runner.Created()) != 1 {
		t.Errorf("%+v", r)
	}

	h = newHarness(t)
	quota := testutil.ReplayDriver(func(string) string {
		return `{"type":"result","subtype":"success","is_error":true,"result":"Credit balance is too low"}` + "\n"
	})
	h.deps.Detect = func(context.Context) []agents.Detected { return []agents.Detected{testutil.Detected(quota)} }
	rep = doctorJSON(t, h.run("doctor", "--test-run", "-o", "json"))
	if c := check(rep, "test_run", types.ClaudeCode); c.Status != statusFailed || !strings.Contains(c.Message, "Credit balance is too low") || !strings.Contains(c.Fix, "no quota left") {
		t.Errorf("quota: %+v", c)
	}

	h = newHarness(t)
	h.answer = "I can't help with that."
	r = h.run("doctor", "--test-run", "-o", "json")
	rep = doctorJSON(t, r)
	if c := check(rep, "test_run", types.ClaudeCode); r.code != ExitSetup || c.Status != statusFailed || !strings.Contains(c.Message, "instead of OK") {
		t.Errorf("%+v", r)
	}
}

func TestCheckRefusesAClaudeSubscription(t *testing.T) {
	h := newHarness(t)
	h.write(t, "lightsage.yaml", minimalConfig)
	sub := &types.AgentCredentials{Source: "macOS Keychain (Claude Code-credentials)", Env: map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "t"}, Logins: []string{agents.ClaudeSubscriptionLogin}}
	h.deps.Detect = func(context.Context) []agents.Detected {
		return []agents.Detected{{Harness: types.ClaudeCode, Driver: agents.Drivers[types.ClaudeCode], Credentials: sub}}
	}
	r := h.run("check")
	if r.code != ExitSetup || !strings.Contains(r.err, "Claude subscription") || !strings.Contains(r.err, "ANTHROPIC_API_KEY") {
		t.Errorf("%+v", r)
	}
	if len(h.runner.Created()) != 0 {
		t.Error("check started a container on a Claude subscription")
	}
}

func TestAgentsSaysOnceWhyAClaudeSubscriptionCantRun(t *testing.T) {
	h := newHarness(t)
	sub := &types.AgentCredentials{Source: "macOS Keychain (Claude Code-credentials)", Env: map[string]string{"CLAUDE_CODE_OAUTH_TOKEN": "t"}, Logins: []string{agents.ClaudeSubscriptionLogin}}
	h.deps.Detect = func(context.Context) []agents.Detected {
		return []agents.Detected{{Harness: types.ClaudeCode, Driver: agents.Drivers[types.ClaudeCode], Credentials: sub}}
	}
	r := h.run("agents")
	if !strings.Contains(r.out, "Claude Code (claude-code): found a login it can't use") || strings.Count(r.out, "Anthropic doesn't allow other tools") != 1 {
		t.Errorf("%s", r.out)
	}
}
