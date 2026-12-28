package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

func buildGosh(t *testing.T) string {
	bin := filepath.Join(t.TempDir(), "gosh")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

// exec runs its program as a child; a signal sent to gosh reaches the program,
// and gosh exits with the program's status.
func TestExecForwardsSignals(t *testing.T) {
	gosh := buildGosh(t)
	cmd := exec.Command(gosh, "-c", `exec sh -c 'trap "exit 7" TERM; echo ready; while :; do sleep 0.05; done'`)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 6)
	if _, err := out.Read(buf); err != nil {
		t.Fatal(err)
	}
	cmd.Process.Signal(syscall.SIGTERM)
	var exitErr *exec.ExitError
	if err := cmd.Wait(); !errors.As(err, &exitErr) || exitErr.ExitCode() != 7 {
		t.Fatalf("want exit 7, got %v", err)
	}
}

func TestExecInheritsIgnoredSignals(t *testing.T) {
	gosh := buildGosh(t)
	cmd := exec.Command("sh", "-c", `trap '' HUP INT; exec "$@"`, "sh", gosh, "-c",
		`exec sh -c 'kill -HUP $$; kill -INT $$; exit 7'`)
	var exitErr *exec.ExitError
	if err := cmd.Run(); !errors.As(err, &exitErr) || exitErr.ExitCode() != 7 {
		t.Fatalf("want exit 7, got %v", err)
	}
}

// A program killed by a signal kills gosh with the same signal.
func TestExecPropagatesSignalDeath(t *testing.T) {
	gosh := buildGosh(t)
	cmd := exec.Command(gosh, "-c", `exec sh -c 'echo ready; while :; do sleep 0.05; done'`)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 6)
	if _, err := out.Read(buf); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	cmd.Process.Signal(syscall.SIGTERM)
	err = cmd.Wait()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("want a signal death, got %v", err)
	}
	ws := exitErr.Sys().(syscall.WaitStatus)
	if !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
		t.Fatalf("want SIGTERM death, got %v", ws)
	}
}

func TestExecPropagatesUSR1Death(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux signal delivery")
	}
	gosh := buildGosh(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, gosh, "-c", `exec sh -c 'kill -USR1 $$'`)
	err := cmd.Run()
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		t.Fatalf("want a signal death, got %v", err)
	}
	ws := exitErr.Sys().(syscall.WaitStatus)
	if !ws.Signaled() || ws.Signal() != syscall.SIGUSR1 {
		t.Fatalf("want SIGUSR1 death, got %v", ws)
	}
}

// A script's arguments are positional parameters even when they look like
// options: entrypoints get `--appendonly yes`.
func TestScriptArgsWithDashes(t *testing.T) {
	gosh := buildGosh(t)
	script := filepath.Join(t.TempDir(), "s.sh")
	if err := os.WriteFile(script, []byte(`echo "$#:$1:$2"`), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command(gosh, script, "--appendonly", "yes").CombinedOutput()
	if err != nil || string(out) != "2:--appendonly:yes\n" {
		t.Fatalf("got %q, %v", out, err)
	}
}
