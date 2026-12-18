package docker

import (
	"context"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/lightsagehq/lightsage-cli/internal/local/proc"
	"github.com/lightsagehq/lightsage-cli/internal/local/types"
)

var FallbackPaths = []string{
	"/Applications/Docker.app/Contents/Resources/bin/docker",
	"/usr/local/bin/docker",
	"/opt/homebrew/bin/docker",
}

const (
	OwnerPIDLabel      = "lightsage.pid"
	OwnerHostLabel     = "lightsage.host"
	DefaultBoxLifetime = 6 * 60 * 60

	runWrapper       = `if command -v bash >/dev/null 2>&1; then exec bash -c "$0"; else exec sh -c "$0"; fi`
	putScript        = `set -e; mkdir -p "$(dirname "$1")"; cat > "$1"`
	putSecretScript  = `set -e; mkdir -p "$(dirname "$1")"; umask 077; cat > "$1"; chmod 600 "$1"`
	getScript        = `if [ ! -e "$1" ]; then exit 44; fi; cat "$1"`
	missingFileExit  = 44
	killedExit       = 137
	hostTimeoutGrace = 10 * time.Second
)

type ExecOptions = proc.Options

type ExecResult = proc.Result

// ExecFunc runs the docker binary with args.
type ExecFunc func(ctx context.Context, bin string, args []string, env []string, opts ExecOptions) (ExecResult, error)

type Options struct {
	Exec         ExecFunc
	Docker       string
	Env          []string
	Exists       func(string) bool
	TimeoutGrace time.Duration
	PID          int
	Hostname     string
	IsAlive      func(pid int) bool
}

type Runner struct {
	exec         ExecFunc
	env          []string
	exists       func(string) bool
	docker       string
	timeoutGrace time.Duration
	pid          int
	hostname     string
	isAlive      func(int) bool
}

func ProcessAlive(pid int) bool {
	p, err := os.FindProcess(pid)
	if err != nil {
		return false
	}
	err = p.Signal(syscall.Signal(0))
	return err == nil || errors.Is(err, syscall.EPERM)
}

func fileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func New(opts Options) *Runner {
	r := &Runner{exec: opts.Exec, env: opts.Env, exists: opts.Exists, docker: opts.Docker, timeoutGrace: opts.TimeoutGrace, pid: opts.PID, hostname: opts.Hostname, isAlive: opts.IsAlive}
	if r.exec == nil {
		r.exec = proc.Run
	}
	if r.env == nil {
		r.env = os.Environ()
	}
	if r.exists == nil {
		r.exists = fileExists
	}
	if r.timeoutGrace == 0 {
		r.timeoutGrace = hostTimeoutGrace
	}
	if r.pid == 0 {
		r.pid = os.Getpid()
	}
	if r.hostname == "" {
		r.hostname, _ = os.Hostname()
	}
	if r.isAlive == nil {
		r.isAlive = ProcessAlive
	}
	return r
}

func envLookup(env []string, key string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if k, v, ok := strings.Cut(env[i], "="); ok && k == key {
			return v
		}
	}
	return ""
}

// FindDocker finds docker on PATH, then in Docker.app and Homebrew.
func FindDocker(pathValue string, exists func(string) bool) string {
	for _, dir := range filepath.SplitList(pathValue) {
		if dir == "" {
			continue
		}
		if c := filepath.Join(dir, "docker"); exists(c) {
			return c
		}
	}
	for _, c := range FallbackPaths {
		if exists(c) {
			return c
		}
	}
	return ""
}

func (r *Runner) Name() string { return "docker" }

func (r *Runner) Docker() string {
	if r.docker != "" {
		return r.docker
	}
	return FindDocker(envLookup(r.env, "PATH"), r.exists)
}

// Available's errors match ErrNotInstalled or ErrNotRunning with errors.Is, so callers can give the right fix.
var (
	ErrNotInstalled = errors.New("docker isn't installed")
	ErrNotRunning   = errors.New("docker isn't running")
)

type availabilityError struct {
	kind error
	msg  string
}

func (e *availabilityError) Error() string        { return e.msg }
func (e *availabilityError) Is(target error) bool { return target == e.kind }

func (r *Runner) Available(ctx context.Context) error {
	bin := r.Docker()
	if bin == "" {
		return &availabilityError{ErrNotInstalled, "Docker isn't installed. Install Docker Desktop: https://docs.docker.com/get-docker/"}
	}
	res, err := r.Exec(ctx, []string{"info", "--format", "{{.ServerVersion}}"}, ExecOptions{Timeout: 15 * time.Second})
	if err != nil {
		return fmt.Errorf("Couldn't run %s.", bin)
	}
	if res.Code == 0 {
		return nil
	}
	return &availabilityError{ErrNotRunning, "Docker is installed but not running. Start Docker Desktop and try again."}
}

func (r *Runner) HasImage(ctx context.Context, image string) (bool, error) {
	res, err := r.Exec(ctx, []string{"image", "inspect", "--format", "{{.Id}}", image}, ExecOptions{Timeout: 15 * time.Second})
	if err != nil {
		return false, err
	}
	if res.Code == 0 {
		return true, nil
	}
	if strings.Contains(strings.ToLower(string(res.Stderr)), "no such image") {
		return false, nil
	}
	return false, errors.New(strings.TrimSpace(string(res.Stderr)))
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// MountArg is m as a --mount value. Docker reads that value as one CSV record, so a field holding a comma
// is quoted; paths with a double quote or a control character are refused.
func MountArg(m types.Mount) (string, error) {
	for _, p := range []string{m.HostPath, m.BoxPath} {
		if p == "" || strings.ContainsRune(p, '"') || strings.ContainsFunc(p, unicode.IsControl) {
			return "", fmt.Errorf("Can't mount %q into the container: the path is empty or has a double quote or control character", p)
		}
	}
	fields := []string{"type=bind", "src=" + m.HostPath, "dst=" + m.BoxPath}
	if m.ReadOnly {
		fields = append(fields, "readonly")
	}
	var b strings.Builder
	w := csv.NewWriter(&b)
	if err := w.Write(fields); err != nil {
		return "", err
	}
	w.Flush()
	return strings.TrimSuffix(b.String(), "\n"), w.Error()
}

func (r *Runner) Create(ctx context.Context, spec types.BoxSpec) (types.Box, error) {
	raw := make([]byte, 6)
	_, _ = rand.Read(raw)
	name := "lightsage-" + hex.EncodeToString(raw)
	labels := map[string]string{}
	for k, v := range spec.Labels {
		labels[k] = v
	}
	labels["lightsage"] = "1"
	labels[OwnerPIDLabel] = strconv.Itoa(r.pid)
	labels[OwnerHostLabel] = r.hostname
	lifetime := spec.Lifetime
	if lifetime <= 0 {
		lifetime = DefaultBoxLifetime
	}
	life := int(math.Max(1, math.Ceil(lifetime)))
	args := []string{"run", "-d", "--rm", "--init", "--name", name, "--security-opt", "no-new-privileges:true", "-w", spec.Workdir}
	if spec.Platform != "" {
		args = append(args, "--platform", spec.Platform)
	}
	for _, k := range sortedKeys(labels) {
		args = append(args, "--label", k+"="+labels[k])
	}
	for _, k := range sortedKeys(spec.Env) {
		args = append(args, "-e", k)
	}
	for _, m := range spec.Mounts {
		mount, err := MountArg(m)
		if err != nil {
			return nil, err
		}
		args = append(args, "--mount", mount)
	}
	args = append(args, spec.Image, "sleep", strconv.Itoa(life))
	res, err := r.Exec(ctx, args, ExecOptions{Env: spec.Env, Timeout: 120 * time.Second})
	if err != nil {
		return nil, err
	}
	if res.Code != 0 {
		return nil, fmt.Errorf("Couldn't start a container from %s: %s", spec.Image, strings.TrimSpace(string(res.Stderr)))
	}
	id := strings.TrimSpace(string(res.Stdout))
	if id == "" {
		id = name
	}
	return &Box{id: id, runner: r}, nil
}

// RemoveOrphans removes this machine's containers whose lightsage process is gone.
func (r *Runner) RemoveOrphans(ctx context.Context) int {
	format := fmt.Sprintf("{{.ID}}\t{{.Label %q}}\t{{.Label %q}}", OwnerPIDLabel, OwnerHostLabel)
	list, err := r.Exec(ctx, []string{"ps", "-a", "--filter", "label=lightsage=1", "--format", format}, ExecOptions{Timeout: 30 * time.Second})
	if err != nil || list.Code != 0 {
		return 0
	}
	orphans := []string{}
	for _, line := range strings.Split(string(list.Stdout), "\n") {
		parts := strings.Split(strings.TrimSpace(line), "\t")
		if len(parts) < 3 || parts[0] == "" || parts[2] != r.hostname {
			continue
		}
		owner, err := strconv.Atoi(parts[1])
		if err != nil || owner <= 0 || owner == r.pid || r.isAlive(owner) {
			continue
		}
		orphans = append(orphans, parts[0])
	}
	if len(orphans) == 0 {
		return 0
	}
	res, err := r.Exec(ctx, append([]string{"rm", "-f"}, orphans...), ExecOptions{Timeout: 60 * time.Second})
	if err != nil || res.Code != 0 {
		return 0
	}
	return len(orphans)
}

func (r *Runner) Exec(ctx context.Context, args []string, opts ExecOptions) (ExecResult, error) {
	bin := r.Docker()
	if bin == "" {
		return ExecResult{}, errors.New("Docker isn't installed.")
	}
	pathValue := filepath.Dir(bin)
	if p := envLookup(r.env, "PATH"); p != "" {
		pathValue += string(os.PathListSeparator) + p
	}
	env := append([]string{}, r.env...)
	env = append(env, "PATH="+pathValue)
	for _, k := range sortedKeys(opts.Env) {
		env = append(env, k+"="+opts.Env[k])
	}
	return r.exec(ctx, bin, args, env, opts)
}

type Box struct {
	id     string
	runner *Runner
	mu     sync.Mutex
	closed bool
}

func (b *Box) ID() string { return b.id }

func (b *Box) Run(ctx context.Context, command string, opts types.RunOptions) (types.RunOutput, error) {
	inner := []string{"sh", "-c", runWrapper, command}
	args := []string{"exec"}
	if opts.Cwd != "" {
		args = append(args, "-w", opts.Cwd)
	}
	for _, k := range sortedKeys(opts.Env) {
		args = append(args, "-e", k)
	}
	args = append(args, b.id)
	var hostTimeout time.Duration
	if opts.Timeout > 0 {
		args = append(args, "timeout", "-s", "KILL", strconv.Itoa(int(math.Ceil(opts.Timeout))))
		hostTimeout = time.Duration(opts.Timeout*float64(time.Second)) + b.runner.timeoutGrace
	}
	args = append(args, inner...)
	started := time.Now()
	res, err := b.runner.Exec(ctx, args, ExecOptions{Env: opts.Env, OnLine: opts.OnLine, Timeout: hostTimeout})
	if err != nil {
		return types.RunOutput{}, err
	}
	elapsed := time.Since(started)
	timedOut := res.Killed || (opts.Timeout > 0 && res.Code == killedExit && elapsed >= time.Duration(opts.Timeout*float64(time.Second))-500*time.Millisecond)
	return types.RunOutput{Text: res.Text, ExitCode: res.Code, TimedOut: timedOut}, nil
}

func (b *Box) Put(ctx context.Context, file string, data []byte, secret bool) error {
	script := putScript
	if secret {
		script = putSecretScript
	}
	res, err := b.runner.Exec(ctx, []string{"exec", "-i", b.id, "sh", "-c", script, "sh", file}, ExecOptions{Input: data, Timeout: 120 * time.Second})
	if err != nil {
		return err
	}
	if res.Code != 0 {
		return fmt.Errorf("Couldn't write %s in the container: %s", file, strings.TrimSpace(string(res.Stderr)))
	}
	return nil
}

func (b *Box) Get(ctx context.Context, file string) ([]byte, error) {
	res, err := b.runner.Exec(ctx, []string{"exec", b.id, "sh", "-c", getScript, "sh", file}, ExecOptions{Timeout: 120 * time.Second})
	if err != nil {
		return nil, err
	}
	if res.Code == missingFileExit {
		return nil, fmt.Errorf("%w: %s", types.ErrBoxFileMissing, file)
	}
	if res.Code != 0 {
		return nil, fmt.Errorf("Couldn't read %s in the container: %s", file, strings.TrimSpace(string(res.Stderr)))
	}
	return res.Stdout, nil
}

func (b *Box) Close() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	b.mu.Unlock()
	_, _ = b.runner.Exec(context.Background(), []string{"rm", "-f", b.id}, ExecOptions{Timeout: 60 * time.Second})
	return nil
}
