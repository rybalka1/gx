package gx

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestOSRunnerRunCaptureHandlesConcurrentStreams(t *testing.T) {
	runner := OSRunner{Stdout: io.Discard, Stderr: io.Discard}
	output, err := runner.RunCapture(context.Background(), "sh", "-c", `i=0; while test $i -lt 2000; do printf 'stdout-%04d\n' "$i"; printf 'stderr-%04d\n' "$i" >&2; i=$((i+1)); done; printf '__GX_MARKER__\n' >&2; exit 127`)
	if err == nil {
		t.Fatal("expected exit error")
	}
	if !strings.Contains(output, "__GX_MARKER__") {
		t.Fatalf("rolling capture lost trailing marker: %q", output)
	}
}

func TestOSRunnerOutputCancelsProcessGroup(t *testing.T) {
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := (OSRunner{}).Output(ctx, "sh", "-c", `echo ready >&2; sh -c 'echo $$ > "$1"; while :; do :; done' sh "$1" & wait`, "sh", ready)
		done <- err
	}()
	deadline := time.After(3 * time.Second)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	var pid int
	for pid == 0 {
		select {
		case <-deadline:
			t.Fatal("child did not start")
		case <-ticker.C:
			data, _ := os.ReadFile(ready)
			pid, _ = strconv.Atoi(strings.TrimSpace(string(data)))
		}
	}
	cancel()
	select {
	case err := <-done:
		var outputErr *processOutputError
		if !errors.Is(err, context.Canceled) || !errors.As(err, &outputErr) || !strings.Contains(outputErr.Stderr, "ready") {
			t.Fatalf("cancellation lost process details: %v", err)
		}
	case <-time.After(time.Second):
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Fatal("Output waited for child pipes after cancellation")
	}
	// Убитый потомок может временно оставаться zombie до reaping системой.
	state, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	if status := strings.TrimSpace(string(state)); status != "" && !strings.HasPrefix(status, "Z") {
		_ = syscall.Kill(pid, syscall.SIGKILL)
		t.Fatalf("probe descendant still running: %s", status)
	}
}

func TestOSRunnerOutputBoundsInheritedPipes(t *testing.T) {
	start := time.Now()
	_, err := (OSRunner{}).Output(t.Context(), "sh", "-c", "sleep 1 & exit 0")
	if !errors.Is(err, exec.ErrWaitDelay) || time.Since(start) >= 900*time.Millisecond {
		t.Fatalf("inherited pipes were not bounded: %v (%s)", err, time.Since(start))
	}
}

func TestTailCaptureKeepsNewestBytes(t *testing.T) {
	capture := &tailCapture{limit: 16}
	_, _ = capture.Write([]byte("0123456789"))
	_, _ = capture.Write([]byte("abcdefghij"))
	if got := capture.String(); got != "456789abcdefghij" {
		t.Fatalf("capture = %q", got)
	}
}

func TestSSHCompatEnvRemapsGhosttyTerm(t *testing.T) {
	env := []string{"HOME=/tmp", "TERM=xterm-ghostty", "PATH=/bin"}
	got := sshCompatEnv("ssh", env)
	if envValue(got, "TERM") != "xterm-256color" {
		t.Fatalf("ssh TERM = %q", envValue(got, "TERM"))
	}
	if envValue(got, "HOME") != "/tmp" {
		t.Fatalf("ssh HOME = %q", envValue(got, "HOME"))
	}
	if sshCompatEnv("scp", []string{"TERM=ghostty"}) == nil {
		t.Fatal("scp should remap ghostty TERM")
	}
	if sshCompatEnv("sh", env) != nil {
		t.Fatal("local commands must keep the inherited TERM")
	}
	if sshCompatEnv("ssh", []string{"TERM=xterm-256color"}) != nil {
		t.Fatal("already-compatible TERM must stay inherited")
	}
}

func TestOutputMarkerOnlyInChildStderr(t *testing.T) {
	marker := "__GX_TEST_MISSING__"
	runner := OSRunner{}
	for _, emit := range []bool{false, true} {
		script := "# " + marker + "\nexit 127"
		if emit {
			script = "printf '%s\\n' '" + marker + "' >&2; exit 127"
		}
		_, err := runner.Output(t.Context(), "sh", "-c", script)
		var processErr *processOutputError
		if !errors.As(err, &processErr) || exitCode(err) != 127 {
			t.Fatalf("lost process error: %v", err)
		}
		if got := isMissingZMX(err, processErr.Stderr, marker); got != emit {
			t.Fatalf("trusted command text: %v", err)
		}
	}
}
