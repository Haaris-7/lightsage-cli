package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/lightsagehq/lightsage-cli/internal/local/agents"
	"github.com/lightsagehq/lightsage-cli/internal/local/commands"
	"github.com/lightsagehq/lightsage-cli/internal/local/runner/docker"
	"github.com/lightsagehq/lightsage-cli/internal/local/store"
	"github.com/lightsagehq/lightsage-cli/internal/local/testutil"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
	"github.com/spf13/cobra"
)

const config = `version: 1
brand:
  name: PostgreSQL
  domain: postgresql.org
competitors: [MySQL]
agents: [claude-code:claude-sonnet-5-5]
samples: 1
prompts:
  - id: isolation-levels
    text: Where are transaction isolation levels documented?
    topic: Databases
evals:
  - id: run-the-cli
    name: Run the CLI
    kind: cli
    prompt: Run the stripe CLI and save its version.
    rules:
      - type: file_exists
        path: stripe-version.txt
    cli:
      binaryDir: ./bin
      bin: stripe
`

// TestCheckInDocker runs `lightsage check` on the real Docker runner and runtime image, with an agent
// that replays a recorded Claude Code stream and runs the CLI the eval installs.
func TestCheckInDocker(t *testing.T) {
	if os.Getenv("LIGHTSAGE_E2E") != "1" {
		t.Skip("set LIGHTSAGE_E2E=1 to run against Docker")
	}
	os.Setenv("LIGHTSAGE_NO_KEYCHAIN", "1")
	ctx := context.Background()
	runner := docker.New(docker.Options{})
	if err := runner.Available(ctx); err != nil {
		t.Fatalf("Docker: %v", err)
	}
	recorded, err := os.ReadFile("../testdata/agents/claude-code/stream.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	driver := testutil.ReplayDriver(func(string) string { return string(recorded) })
	replay := driver.Invocation
	driver.Invocation = func(in types.InvocationInput) types.Invocation {
		inv := replay(in)
		if !in.NoTools {
			inv.Command = "cat " + testutil.ReplayPath + " && (command -v stripe >/dev/null && stripe > /workspace/stripe-version.txt || true)"
		}
		return inv
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "lightsage.yaml"), []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	bin, _ := os.ReadFile("../testdata/bin/stripe")
	_ = os.MkdirAll(filepath.Join(dir, "bin"), 0o755)
	if err := os.WriteFile(filepath.Join(dir, "bin", "stripe"), bin, 0o755); err != nil {
		t.Fatal(err)
	}

	d := commands.Deps{
		Runner: func() types.Runner { return runner },
		Detect: func(context.Context) []agents.Detected { return []agents.Detected{testutil.Detected(driver)} },
		Env:    map[string]string{},
		Image:  docker.RuntimeImage(nil),
		Stdin:  strings.NewReader(""),
		APIKey: func(*cobra.Command) string { return "" },
		APIURL: func(*cobra.Command) string { return "" },
		Cwd:    dir,
	}
	root := &cobra.Command{Use: "lightsage", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().StringP("output-format", "o", "pretty", "")
	root.PersistentFlags().String("jq", "", "")
	root.PersistentFlags().String("color", "never", "")
	commands.Register(root, &d)
	var out, errOut bytes.Buffer
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs([]string{"check", "--full", "--yes", "-o", "json", "--fail-on", "experience>0"})
	err = root.ExecuteContext(ctx)
	t.Log(errOut.String())
	if err != nil {
		t.Fatalf("check failed: %v\n%s", err, out.String())
	}

	var card types.Scorecard
	if err := json.Unmarshal(out.Bytes(), &card); err != nil {
		t.Fatalf("stdout isn't the scorecard JSON: %v\n%s", err, out.String())
	}
	if card.Scores[types.Discovery].Total != 1 || card.Scores[types.Experience].Total != 1 || card.Scores[types.Experience].Misses != 0 {
		t.Errorf("scores = %+v", card.Scores)
	}

	st := store.At(dir)
	results, err := st.ReadResults(card.SessionID)
	if err != nil || len(results) != 2 {
		t.Fatalf("results = %d, %v", len(results), err)
	}
	for _, r := range results {
		if r.Status != types.StatusCompleted {
			t.Errorf("%s: %s %s", r.Run.ID, r.Status, r.Error)
		}
		transcript, err := st.ReadTranscript(card.SessionID, r.Run.ID)
		if err != nil || len(transcript.Events) == 0 {
			t.Errorf("%s: no transcript events (%v)", r.Run.ID, err)
		}
	}
	diff, _ := st.ReadDiff(card.SessionID, "experience.run-the-cli.claude-code_claude-sonnet-5-5.0")
	if !strings.Contains(diff, "stripe-version.txt") || !strings.Contains(diff, "+stripe 1.0.0") {
		t.Errorf("diff = %q", diff)
	}

	left, err := exec.Command(dockerPath(runner), "ps", "-aq", "--filter", "label=lightsage=1", "--filter", "label="+docker.OwnerPIDLabel+"="+strconv.Itoa(os.Getpid())).Output()
	if err != nil || strings.TrimSpace(string(left)) != "" {
		t.Errorf("containers left behind: %q (%v)", left, err)
	}
}

func dockerPath(r *docker.Runner) string { return r.Docker() }
