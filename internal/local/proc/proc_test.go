package proc

import (
	"context"
	"os"
	"slices"
	"testing"
	"time"
)

func TestRunStreamsLines(t *testing.T) {
	lines := []string{}
	res, err := Run(context.Background(), "/bin/sh", []string{"-c", `printf 'a\nb\npartial'; echo warn >&2; exit 3`}, os.Environ(), Options{OnLine: func(l, s string) { lines = append(lines, s+":"+l) }})
	if err != nil {
		t.Fatal(err)
	}
	if res.Code != 3 || res.Killed {
		t.Fatal(res)
	}
	for _, want := range []string{"stdout:a", "stdout:b", "stdout:partial", "stderr:warn"} {
		if !slices.Contains(lines, want) {
			t.Fatal(lines)
		}
	}
}

func TestRunKillsProcessGroupOnTimeout(t *testing.T) {
	started := time.Now()
	res, err := Run(context.Background(), "/bin/sh", []string{"-c", "sleep 30 & sleep 30; wait"}, os.Environ(), Options{Timeout: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Killed || time.Since(started) > 10*time.Second {
		t.Fatal(res, time.Since(started))
	}
}

func TestRunPassesStdin(t *testing.T) {
	res, err := Run(context.Background(), "/bin/sh", []string{"-c", "cat"}, os.Environ(), Options{Input: []byte("hello")})
	if err != nil || string(res.Stdout) != "hello" {
		t.Fatal(res, err)
	}
}
