package commands

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/lightsagehq/cli/internal/local/agents"
	"github.com/lightsagehq/cli/internal/local/capture"
	"github.com/lightsagehq/cli/internal/local/run"
	"github.com/lightsagehq/cli/internal/local/types"
	"github.com/spf13/cobra"
)

// Check statuses. Anything but ok and skipped fails the check.
const (
	statusOK         = "ok"
	statusMissing    = "missing"
	statusExpired    = "expired"
	statusNotAllowed = "not_allowed"
	statusFailed     = "failed"
	statusSkipped    = "skipped"
)

const (
	doctorTestPrompt  = "Reply with the word OK and nothing else."
	doctorTestTimeout = 120
	anthropicKeyFix   = "Create a key at https://platform.claude.com/settings/keys and set ANTHROPIC_API_KEY"
)

// ImageChecker is a runner that can tell whether an image is on this machine.
type ImageChecker interface {
	HasImage(ctx context.Context, image string) (bool, error)
}

type doctorCheck struct {
	Name    string        `json:"name"`
	Agent   types.Harness `json:"agent,omitempty"`
	Status  string        `json:"status"`
	Message string        `json:"message"`
	Fix     string        `json:"fix,omitempty"`
}

type doctorReport struct {
	OK     bool          `json:"ok"`
	Checks []doctorCheck `json:"checks"`
}

func newDoctorCmd(d *Deps) *cobra.Command {
	c := &cobra.Command{
		Use:   "doctor",
		Short: "Check that Docker, the runtime image and your agent logins are ready to run",
		Long: "Check that this machine can run coding agents: Docker is running, the runtime image is here, and each agent is signed in with a login Lightsage may use.\n\n" +
			"Claude Code runs only on ANTHROPIC_API_KEY: Anthropic doesn't allow other tools to run Claude Code on a Claude subscription.\n" +
			"--test-run also sends each ready agent a one-line prompt, which uses a little of your plan or key.\n\n" +
			"Exit codes: 0 ready, 3 something to set up.",
		Args: usageArgs(cobra.NoArgs),
		RunE: runE(d, runDoctor),
	}
	c.Flags().StringSlice("agents", nil, "harnesses to check, e.g. claude-code,codex (default: every agent)")
	c.Flags().Bool("test-run", false, "send each ready agent a one-line prompt in Docker")
	return c
}

func runDoctor(cmd *cobra.Command, _ []string, d Deps) error {
	requested, _ := cmd.Flags().GetStringSlice("agents")
	testRun, _ := cmd.Flags().GetBool("test-run")
	harnesses := agents.Harnesses
	if len(requested) > 0 {
		harnesses = nil
		for _, a := range requested {
			h := types.Harness(a)
			if ref, ok := agents.ParseID(a); ok {
				h = ref.Harness
			}
			if !agents.IsHarness(string(h)) {
				return usageError("Unknown agent %q. Use a harness: %s", a, harnessNames())
			}
			if !slices.Contains(harnesses, h) {
				harnesses = append(harnesses, h)
			}
		}
	}
	report := diagnose(cmd.Context(), d, harnesses, len(requested) > 0, testRun)
	if err := emit(cmd, report, renderDoctor(report)); err != nil {
		return err
	}
	if !report.OK {
		return &Error{Code: ExitSetup, msg: "Something to set up: see the checks above", rendered: true}
	}
	return nil
}

func harnessNames() string {
	names := []string{}
	for _, h := range agents.Harnesses {
		names = append(names, string(h))
	}
	return strings.Join(names, ", ")
}

// diagnose runs every check. Without explicit agents, it's ready when at least one agent is; with them,
// every named agent has to be.
func diagnose(ctx context.Context, d Deps, harnesses []types.Harness, explicit, testRun bool) doctorReport {
	r := doctorReport{Checks: []doctorCheck{}}
	runner := d.Runner()
	dockerOK := true
	if err := runner.Available(ctx); err != nil {
		dockerOK = false
		r.Checks = append(r.Checks, doctorCheck{Name: "docker", Status: statusMissing, Message: err.Error(), Fix: "Start Docker Desktop or OrbStack, or run `colima start`"})
	} else {
		r.Checks = append(r.Checks, doctorCheck{Name: "docker", Status: statusOK, Message: "Docker is running"})
	}
	r.Checks = append(r.Checks, imageCheck(ctx, runner, d.Image, dockerOK))

	detected := map[types.Harness]agents.Detected{}
	for _, det := range d.Detect(ctx) {
		detected[det.Harness] = det
	}
	ready := []run.SelectedAgent{}
	agentFailed := false
	for _, h := range harnesses {
		c, sel := agentCheck(h, detected, explicit)
		if c.Status == statusOK {
			ready = append(ready, sel)
		} else if c.Status != statusSkipped {
			agentFailed = true
		}
		r.Checks = append(r.Checks, c)
	}
	if len(ready) == 0 && !agentFailed {
		r.Checks = append(r.Checks, doctorCheck{Name: "agents", Status: statusMissing, Message: "No coding agent is ready to run", Fix: "Sign in to one: " + strings.Join(signInLines(), "; ")})
	}

	if testRun {
		for _, sel := range ready {
			r.Checks = append(r.Checks, testRunCheck(ctx, runner, d.Image, sel, dockerOK))
		}
	}

	imageReady := r.Checks[1].Status == statusOK
	r.OK = dockerOK && imageReady && len(ready) > 0
	for _, c := range r.Checks {
		if c.Name == "test_run" && c.Status != statusOK {
			r.OK = false
		}
	}
	if explicit && agentFailed {
		r.OK = false
	}
	return r
}

func imageCheck(ctx context.Context, runner types.Runner, image string, dockerOK bool) doctorCheck {
	c := doctorCheck{Name: "image", Message: image}
	checker, ok := runner.(ImageChecker)
	switch {
	case !dockerOK:
		c.Status, c.Message = statusSkipped, "Needs Docker first"
	case !ok:
		c.Status = statusOK
	default:
		has, err := checker.HasImage(ctx, image)
		switch {
		case err != nil:
			c.Status, c.Message = statusFailed, fmt.Sprintf("Couldn't check for %s: %s", image, err)
		case has:
			c.Status, c.Message = statusOK, image+" is here"
		default:
			c.Status = statusMissing
			c.Message = image + " isn't on this machine yet"
			c.Fix = "docker pull " + image
		}
	}
	return c
}

// agentCheck reports whether one harness can run here, and the agent to test-run when it can.
func agentCheck(h types.Harness, detected map[types.Harness]agents.Detected, explicit bool) (doctorCheck, run.SelectedAgent) {
	driver := agents.Drivers[h]
	label := string(h)
	if driver != nil {
		label = driver.Label
	}
	c := doctorCheck{Name: "agent", Agent: h}
	found, ok := detected[h]
	if !ok {
		c.Status, c.Message, c.Fix = statusMissing, label+" isn't signed in", signInFor(h)
		if !explicit {
			c.Status = statusSkipped
		}
		return c, run.SelectedAgent{}
	}
	creds := found.Credentials
	if h == types.ClaudeCode && slices.Contains(creds.Logins, "claude-subscription") {
		c.Status = statusNotAllowed
		c.Message = "Found your Claude subscription login. Anthropic doesn't allow other tools to run Claude Code on it, so runs need an API key"
		c.Fix = anthropicKeyFix
		return c, run.SelectedAgent{}
	}
	if err := run.AssertLoginFresh(h, found.Driver.Label, creds, run.DefaultTimeout, run.NowMs()); err != nil {
		c.Status, c.Message, c.Fix = statusExpired, err.Error(), signInFor(h)
		return c, run.SelectedAgent{}
	}
	model := found.Driver.DefaultFor(creds)
	if found.Driver.Supports != nil {
		if err := found.Driver.Supports(model, creds); err != nil {
			c.Status, c.Message, c.Fix = statusFailed, err.Error(), signInFor(h)
			return c, run.SelectedAgent{}
		}
	}
	id := agents.ID(h, model)
	c.Status, c.Message = statusOK, fmt.Sprintf("%s is ready (%s), default %s", found.Driver.Label, creds.Source, id)
	return c, run.SelectedAgent{ID: id, Model: model, Driver: found.Driver, Credentials: types.CredentialsFor(creds, model)}
}

func signInFor(h types.Harness) string {
	if h == types.ClaudeCode {
		return anthropicKeyFix
	}
	if d := agents.Drivers[h]; d != nil {
		return d.SignIn
	}
	return ""
}

func signInLines() []string {
	lines := []string{}
	for _, h := range agents.Harnesses {
		lines = append(lines, fmt.Sprintf("%s: %s", h, signInFor(h)))
	}
	return lines
}

func testRunCheck(ctx context.Context, runner types.Runner, image string, sel run.SelectedAgent, dockerOK bool) doctorCheck {
	c := doctorCheck{Name: "test_run", Agent: sel.Driver.Harness}
	if !dockerOK {
		c.Status, c.Message = statusSkipped, "Needs Docker first"
		return c
	}
	tracker := run.NewBoxTracker(runner)
	defer tracker.CloseAll()
	out, err := run.RunAgentInBox(ctx, run.AgentRunInput{
		Tracker: tracker, Image: image, Driver: sel.Driver, Credentials: sel.Credentials, Model: sel.Model,
		Prompt: doctorTestPrompt, NoTools: true, Timeout: doctorTestTimeout, Labels: map[string]string{"lightsage.role": "doctor"},
	})
	answer, _, answered := capture.FinalAnswer(types.Transcript{Meta: types.TranscriptMeta{RunID: "doctor", Agent: sel.ID}, Events: out.Events})
	problem := ""
	switch {
	case err != nil:
		problem = err.Error()
	case agentError(out.Events) != "":
		// The agent's own error ("Quota exceeded", "invalid API key") says more than its exit code.
		problem = agentError(out.Events)
	case out.Error != "":
		problem = out.Error
	case out.TimedOut:
		problem = fmt.Sprintf("No answer within %d seconds", doctorTestTimeout)
	case !answered:
		problem = "The agent gave no answer"
	}
	switch {
	case problem != "":
		c.Status, c.Message, c.Fix = statusFailed, fmt.Sprintf("%s: %s", sel.ID, truncate(problem, 200)), testRunFix(sel.Driver.Harness, problem)
	case !strings.Contains(strings.ToUpper(answer), "OK"):
		c.Status, c.Message = statusFailed, fmt.Sprintf("%s answered %q instead of OK", sel.ID, truncate(answer, 80))
	default:
		c.Status, c.Message = statusOK, fmt.Sprintf("%s answered in Docker", sel.ID)
	}
	return c
}

func agentError(events []types.Event) string {
	for _, e := range events {
		if e.Type == "error" && e.Message != "" {
			return e.Message
		}
	}
	return ""
}

func testRunFix(h types.Harness, problem string) string {
	low := strings.ToLower(problem)
	if strings.Contains(low, "quota") || strings.Contains(low, "billing") || strings.Contains(low, "credit balance") {
		return "The account behind this login or key has no quota left: add credits, or use another key or login. " + signInFor(h)
	}
	return signInFor(h)
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

var doctorMarks = map[string]string{statusOK: "✓", statusSkipped: "-"}

func renderDoctor(r doctorReport) string {
	lines := []string{}
	for _, c := range r.Checks {
		mark := doctorMarks[c.Status]
		if mark == "" {
			mark = "✗"
		}
		name := c.Name
		if c.Agent != "" {
			name = string(c.Agent)
			if c.Name == "test_run" {
				name += " test run"
			}
		}
		lines = append(lines, fmt.Sprintf("%s %-22s %s", mark, name, c.Message))
		if c.Fix != "" && c.Status != statusOK && c.Status != statusSkipped {
			lines = append(lines, "  Fix: "+c.Fix)
		}
	}
	lines = append(lines, "")
	if r.OK {
		lines = append(lines, "Ready to run: lightsage check")
	} else {
		lines = append(lines, "Not ready yet. Fix the ✗ lines above, then run lightsage doctor again.")
	}
	return strings.Join(lines, "\n")
}
