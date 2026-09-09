package gx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Runner interface {
	Run(ctx context.Context, name string, args ...string) error
	Output(ctx context.Context, name string, args ...string) ([]byte, error)
}

type CapturingRunner interface {
	RunCapture(ctx context.Context, name string, args ...string) (string, error)
}

type OSRunner struct {
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

func (r OSRunner) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	if env := sshCompatEnv(name, os.Environ()); env != nil {
		cmd.Env = env
	}
	return cmd
}

func (r OSRunner) Run(ctx context.Context, name string, args ...string) error {
	cmd := r.command(ctx, name, args...)
	cmd.Stdin = r.Stdin
	cmd.Stdout = r.Stdout
	cmd.Stderr = r.Stderr
	return cmd.Run()
}

func (r OSRunner) RunCapture(ctx context.Context, name string, args ...string) (string, error) {
	cmd := r.command(ctx, name, args...)
	cmd.Stdin = r.Stdin
	capture := &tailCapture{limit: 16 * 1024}
	stdout := r.Stdout
	if stdout == nil {
		stdout = io.Discard
	}
	stderr := r.Stderr
	if stderr == nil {
		stderr = io.Discard
	}
	cmd.Stdout = io.MultiWriter(stdout, capture)
	cmd.Stderr = io.MultiWriter(stderr, capture)
	err := cmd.Run()
	return capture.String(), err
}

func (r OSRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := r.command(ctx, name, args...)
	// Только captured probes получают отдельную группу: terminal attach
	// сохраняет исходные потоки и управление терминалом.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	// Потомок может отделиться от группы, сохранив pipe открытым.
	cmd.WaitDelay = 100 * time.Millisecond
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, &processOutputError{Name: name, Stderr: stderr.String(), Err: errors.Join(err, ctx.Err())}
	}
	return out, nil
}

// processOutputError отделяет фактический stderr от контекста запуска.
type processOutputError struct {
	Name   string
	Stderr string
	Err    error
}

func (e *processOutputError) Error() string {
	return fmt.Sprintf("%s failed: %v: %s", e.Name, e.Err, e.Stderr)
}
func (e *processOutputError) Unwrap() error { return e.Err }

// sshCompatEnv remaps Ghostty's TERM for ssh/scp. gx execs those binaries
// directly, so a shell ssh() wrapper never runs.
func sshCompatEnv(name string, env []string) []string {
	if name != "ssh" && name != "scp" {
		return nil
	}
	switch envValue(env, "TERM") {
	case "xterm-ghostty", "ghostty":
		return replaceEnv(env, "TERM", "xterm-256color")
	default:
		return nil
	}
}

func envValue(env []string, key string) string {
	prefix := key + "="
	value := ""
	for _, item := range env {
		if strings.HasPrefix(item, prefix) {
			value = item[len(prefix):]
		}
	}
	return value
}

func replaceEnv(env []string, key, value string) []string {
	prefix := key + "="
	out := make([]string, 0, len(env)+1)
	found := false
	for _, item := range env {
		if strings.HasPrefix(item, prefix) {
			if !found {
				out = append(out, prefix+value)
				found = true
			}
			continue
		}
		out = append(out, item)
	}
	if !found {
		out = append(out, prefix+value)
	}
	return out
}

type tailCapture struct {
	mu     sync.Mutex
	buffer []byte
	limit  int
}

func (w *tailCapture) Write(data []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(data) >= w.limit {
		w.buffer = append(w.buffer[:0], data[len(data)-w.limit:]...)
		return len(data), nil
	}
	if excess := len(w.buffer) + len(data) - w.limit; excess > 0 {
		copy(w.buffer, w.buffer[excess:])
		w.buffer = w.buffer[:len(w.buffer)-excess]
	}
	w.buffer = append(w.buffer, data...)
	return len(data), nil
}

func (w *tailCapture) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(w.buffer)
}
