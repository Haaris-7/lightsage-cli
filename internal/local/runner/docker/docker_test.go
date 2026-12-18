package docker

import (
	"context"
	"encoding/csv"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

type call struct {
	args  []string
	env   []string
	stdin []byte
}

type reply struct {
	stdout string
	stderr string
	code   int
}

func fakeExec(fn func(args []string) reply) (ExecFunc, *[]call) {
	calls := &[]call{}
	return func(_ context.Context, _ string, args []string, env []string, opts ExecOptions) (ExecResult, error) {
		*calls = append(*calls, call{args: args, env: env, stdin: opts.Input})
		r := fn(args)
		if opts.OnLine != nil {
			for _, stream := range []struct{ name, text string }{{"stdout", r.stdout}, {"stderr", r.stderr}} {
				for _, line := range strings.Split(stream.text, "\n") {
					if line != "" {
						opts.OnLine(line, stream.name)
					}
				}
			}
		}
		return ExecResult{Stdout: []byte(r.stdout), Stderr: []byte(r.stderr), Text: r.stdout + r.stderr, Code: r.code}, nil
	}, calls
}

var spec = types.BoxSpec{
	Image:    "ghcr.io/lightsagehq/lightsage-runtime:test",
	Env:      map[string]string{"ANTHROPIC_API_KEY": "sk-secret-value"},
	Mounts:   []types.Mount{{HostPath: "/host/build", BoxPath: "/opt/build", ReadOnly: true}},
	Workdir:  "/workspace",
	Platform: "linux/arm64",
	Labels:   map[string]string{"run": "r1"},
}

func newRunner(fn func(args []string) reply) (*Runner, *[]call) {
	exec, calls := fakeExec(fn)
	return New(Options{Exec: exec, Docker: "/usr/bin/docker", Env: []string{"PATH=/usr/bin"}, TimeoutGrace: 10 * time.Millisecond, PID: 4242, Hostname: "laptop"}), calls
}

func TestFindDocker(t *testing.T) {
	if got := FindDocker("/a:/b", func(f string) bool { return f == "/b/docker" }); got != "/b/docker" {
		t.Fatal(got)
	}
	app := "/Applications/Docker.app/Contents/Resources/bin/docker"
	if got := FindDocker("/usr/bin", func(f string) bool { return f == app }); got != app {
		t.Fatal(got)
	}
	if got := FindDocker("/usr/bin", func(string) bool { return false }); got != "" {
		t.Fatal(got)
	}
}

func TestRuntimeImage(t *testing.T) {
	if RuntimeImage(func(string) string { return "" }) != DefaultImage() || !strings.HasPrefix(DefaultImage(), "ghcr.io/lightsagehq/lightsage-runtime:") {
		t.Fatal("default image")
	}
	if RuntimeImage(func(string) string { return "my/image:dev" }) != "my/image:dev" {
		t.Fatal("override")
	}
}

func TestHasImage(t *testing.T) {
	r, calls := newRunner(func([]string) reply { return reply{stdout: "sha256:abc\n"} })
	if has, err := r.HasImage(context.Background(), "img:1"); !has || err != nil {
		t.Fatal(has, err)
	}
	if got := strings.Join((*calls)[0].args, " "); got != "image inspect --format {{.Id}} img:1" {
		t.Fatal(got)
	}
	r, _ = newRunner(func([]string) reply {
		return reply{code: 1, stderr: "Error response from daemon: No such image: img:1"}
	})
	if has, err := r.HasImage(context.Background(), "img:1"); has || err != nil {
		t.Fatal(has, err)
	}
	r, _ = newRunner(func([]string) reply { return reply{code: 1, stderr: "permission denied"} })
	if _, err := r.HasImage(context.Background(), "img:1"); err == nil || !strings.Contains(err.Error(), "permission denied") {
		t.Fatal(err)
	}
}

func TestAvailable(t *testing.T) {
	r, _ := newRunner(func([]string) reply { return reply{stdout: "29.0.0\n"} })
	if err := r.Available(context.Background()); err != nil {
		t.Fatal(err)
	}
	r, _ = newRunner(func([]string) reply { return reply{code: 1, stderr: "Cannot connect"} })
	if err := r.Available(context.Background()); err == nil || !strings.Contains(err.Error(), "not running") || !errors.Is(err, ErrNotRunning) {
		t.Fatal(err)
	}
	none := New(Options{Env: []string{"PATH="}, Exists: func(string) bool { return false }})
	if err := none.Available(context.Background()); err == nil || !strings.Contains(err.Error(), "isn't installed") || !errors.Is(err, ErrNotInstalled) || errors.Is(err, ErrNotRunning) {
		t.Fatal(err)
	}
}

func TestCreate(t *testing.T) {
	r, calls := newRunner(func([]string) reply { return reply{stdout: "abc123\n"} })
	box, err := r.Create(context.Background(), spec)
	if err != nil {
		t.Fatal(err)
	}
	if box.ID() != "abc123" {
		t.Fatal(box.ID())
	}
	args := (*calls)[0].args
	if !slices.Equal(args[:4], []string{"run", "-d", "--rm", "--init"}) {
		t.Fatal(args)
	}
	if !slices.Equal(args[len(args)-3:], []string{spec.Image, "sleep", "21600"}) {
		t.Fatal(args)
	}
	for _, want := range []string{"--platform", "type=bind,src=/host/build,dst=/opt/build,readonly", "run=r1", "lightsage.pid=4242", "lightsage.host=laptop", "lightsage=1"} {
		if !slices.Contains(args, want) {
			t.Fatalf("missing %s in %v", want, args)
		}
	}
	if slices.Contains(args, "--network") {
		t.Fatal("network flag")
	}
	i := slices.Index(args, "ANTHROPIC_API_KEY")
	if i < 1 || args[i-1] != "-e" {
		t.Fatal(args)
	}
	if strings.Contains(strings.Join(args, " "), "sk-secret-value") {
		t.Fatal("secret on command line")
	}
	if !slices.Contains((*calls)[0].env, "ANTHROPIC_API_KEY=sk-secret-value") {
		t.Fatal("secret not in env")
	}
}

func TestMountArgQuotesCommas(t *testing.T) {
	got, err := MountArg(types.Mount{HostPath: "/tmp/x,src=/Users", BoxPath: "/opt/lightsage/bin", ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	if got != `type=bind,"src=/tmp/x,src=/Users",dst=/opt/lightsage/bin,readonly` {
		t.Fatal(got)
	}
	fields, err := csv.NewReader(strings.NewReader(got)).Read()
	if err != nil || !slices.Equal(fields, []string{"type=bind", "src=/tmp/x,src=/Users", "dst=/opt/lightsage/bin", "readonly"}) {
		t.Fatalf("docker would read %q (%v)", fields, err)
	}
	if got, _ := MountArg(types.Mount{HostPath: "/host/build", BoxPath: "/opt/build"}); got != "type=bind,src=/host/build,dst=/opt/build" {
		t.Fatal(got)
	}
}

func TestMountArgRefusesQuotesAndControlCharacters(t *testing.T) {
	for _, path := range []string{"", `/tmp/a"b`, "/tmp/a\nb", "/tmp/a\rb", "/tmp/a\x00b", "/tmp/a\tb"} {
		if _, err := MountArg(types.Mount{HostPath: path, BoxPath: "/opt/build"}); err == nil {
			t.Errorf("accepted host path %q", path)
		}
		if _, err := MountArg(types.Mount{HostPath: "/host", BoxPath: path}); err == nil {
			t.Errorf("accepted box path %q", path)
		}
	}
	r, calls := newRunner(func([]string) reply { return reply{stdout: "abc\n"} })
	s := spec
	s.Mounts = []types.Mount{{HostPath: "/tmp/x\n", BoxPath: "/opt/build"}}
	if _, err := r.Create(context.Background(), s); err == nil || len(*calls) != 0 {
		t.Fatalf("err=%v calls=%d", err, len(*calls))
	}
}

func TestCreateFailsWithDockerMessage(t *testing.T) {
	r, _ := newRunner(func([]string) reply { return reply{code: 125, stderr: "Unable to find image"} })
	if _, err := r.Create(context.Background(), spec); err == nil || !strings.Contains(err.Error(), "Unable to find image") {
		t.Fatal(err)
	}
}

func TestCreateLifetime(t *testing.T) {
	r, calls := newRunner(func([]string) reply { return reply{stdout: "abc\n"} })
	s := spec
	s.Lifetime = 1234.2
	if _, err := r.Create(context.Background(), s); err != nil {
		t.Fatal(err)
	}
	args := (*calls)[0].args
	if !slices.Equal(args[len(args)-2:], []string{"sleep", "1235"}) {
		t.Fatal(args)
	}
}

func TestRemoveOrphans(t *testing.T) {
	listing := strings.Join([]string{"dead1\t111\tlaptop", "alive\t222\tlaptop", "mine\t4242\tlaptop", "other\t111\tserver", "nolabel\t\t"}, "\n")
	exec, calls := fakeExec(func(args []string) reply {
		if args[0] == "ps" {
			return reply{stdout: listing + "\n"}
		}
		return reply{}
	})
	r := New(Options{Exec: exec, Docker: "/usr/bin/docker", Env: []string{"PATH=/usr/bin"}, PID: 4242, Hostname: "laptop", IsAlive: func(pid int) bool { return pid == 222 }})
	if n := r.RemoveOrphans(context.Background()); n != 1 {
		t.Fatal(n)
	}
	if !slices.Contains((*calls)[0].args, "label=lightsage=1") {
		t.Fatal((*calls)[0].args)
	}
	if !slices.Equal((*calls)[1].args, []string{"rm", "-f", "dead1"}) {
		t.Fatal((*calls)[1].args)
	}
	r2, calls2 := newRunner(func([]string) reply { return reply{} })
	if r2.RemoveOrphans(context.Background()) != 0 || len(*calls2) != 1 {
		t.Fatal("expected nothing removed")
	}
}

func newBox(t *testing.T, fn func(args []string) reply) (types.Box, *[]call) {
	created := false
	r, calls := newRunner(func(args []string) reply {
		if !created {
			created = true
			return reply{stdout: "box1\n"}
		}
		return fn(args)
	})
	s := spec
	s.Env = map[string]string{}
	box, err := r.Create(context.Background(), s)
	if err != nil {
		t.Fatal(err)
	}
	return box, calls
}

func TestBoxRun(t *testing.T) {
	box, calls := newBox(t, func([]string) reply { return reply{stdout: "{\"a\":1}\n{\"b\":2}", stderr: "warn", code: 3} })
	lines := []string{}
	out, err := box.Run(context.Background(), "echo hi", types.RunOptions{Cwd: "/workspace", Env: map[string]string{"TOKEN": "t0p"}, Timeout: 60, OnLine: func(l, s string) { lines = append(lines, s+":"+l) }})
	if err != nil {
		t.Fatal(err)
	}
	if out.ExitCode != 3 || out.TimedOut || !strings.Contains(out.Text, `{"a":1}`) {
		t.Fatal(out)
	}
	if !slices.Equal(lines, []string{`stdout:{"a":1}`, `stdout:{"b":2}`, "stderr:warn"}) {
		t.Fatal(lines)
	}
	args := (*calls)[1].args
	if !slices.Equal(args[:6], []string{"exec", "-w", "/workspace", "-e", "TOKEN", "box1"}) || !slices.Equal(args[6:10], []string{"timeout", "-s", "KILL", "60"}) || args[len(args)-1] != "echo hi" {
		t.Fatal(args)
	}
	if strings.Contains(strings.Join(args, " "), "t0p") || !slices.Contains((*calls)[1].env, "TOKEN=t0p") {
		t.Fatal("token handling")
	}
}

func TestBoxPutSecret(t *testing.T) {
	box, calls := newBox(t, func([]string) reply { return reply{} })
	if err := box.Put(context.Background(), "/home/node/.codex/auth.json", []byte(`{"token":"s3cret"}`), true); err != nil {
		t.Fatal(err)
	}
	c := (*calls)[1]
	if !slices.Equal(c.args[:3], []string{"exec", "-i", "box1"}) || c.args[len(c.args)-1] != "/home/node/.codex/auth.json" {
		t.Fatal(c.args)
	}
	if !slices.ContainsFunc(c.args, func(a string) bool { return strings.Contains(a, "umask 077") && strings.Contains(a, "chmod 600") }) {
		t.Fatal(c.args)
	}
	if strings.Contains(strings.Join(c.args, " "), "s3cret") || string(c.stdin) != `{"token":"s3cret"}` {
		t.Fatal("stdin")
	}
}

func TestBoxPutErrorHidesContents(t *testing.T) {
	box, _ := newBox(t, func([]string) reply { return reply{code: 1, stderr: "Permission denied"} })
	err := box.Put(context.Background(), "/etc/x", []byte("s3cret"), true)
	if err == nil || !strings.Contains(err.Error(), "/etc/x in the container: Permission denied") || strings.Contains(err.Error(), "s3cret") {
		t.Fatal(err)
	}
}

func TestBoxGet(t *testing.T) {
	box, _ := newBox(t, func(args []string) reply {
		if args[len(args)-1] == "/missing" {
			return reply{code: 44}
		}
		return reply{stdout: string([]byte{0, 1, 255})}
	})
	data, err := box.Get(context.Background(), "/workspace/out.bin")
	if err != nil || !slices.Equal(data, []byte{0, 1, 255}) {
		t.Fatal(data, err)
	}
	if _, err := box.Get(context.Background(), "/missing"); !errors.Is(err, types.ErrBoxFileMissing) {
		t.Fatal(err)
	}
}

func TestBoxCloseOnce(t *testing.T) {
	box, calls := newBox(t, func([]string) reply { return reply{} })
	_ = box.Close()
	_ = box.Close()
	if len(*calls) != 2 || !slices.Equal((*calls)[1].args, []string{"rm", "-f", "box1"}) {
		t.Fatal(*calls)
	}
}
