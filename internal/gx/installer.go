package gx

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type Installer interface {
	Platform(context.Context) (Platform, error)
	Run(context.Context, string) error
	Output(context.Context, string) ([]byte, error)
	Put(context.Context, string, string) error
}

type localInstaller struct {
	runner Runner
	goos   string
	goarch string
}

func newLocalInstaller(runner Runner) Installer {
	return localInstaller{runner: runner, goos: runtime.GOOS, goarch: runtime.GOARCH}
}

func (i localInstaller) Platform(context.Context) (Platform, error) {
	return Platform{OS: normalizeOS(i.goos), Arch: normalizeArch(i.goarch)}, nil
}

func (i localInstaller) Run(ctx context.Context, script string) error {
	return i.runner.Run(ctx, "sh", "-lc", script)
}

func (i localInstaller) Output(ctx context.Context, script string) ([]byte, error) {
	return i.runner.Output(ctx, "sh", "-lc", script)
}

func (i localInstaller) Put(_ context.Context, source, destination string) error {
	src, err := os.Open(source)
	if err != nil {
		return err
	}
	defer src.Close()

	if err := os.MkdirAll(filepath.Dir(destination), 0750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(destination), ".gx-put-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)

	if _, err := io.Copy(tmp, src); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Chmod(0755); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, destination)
}

type remoteInstaller struct {
	runner Runner
	host   string
}

func newRemoteInstaller(runner Runner, host string) Installer {
	return remoteInstaller{runner: runner, host: host}
}

func (i remoteInstaller) Platform(ctx context.Context) (Platform, error) {
	out, err := i.Output(ctx, "uname -s && uname -m")
	if err != nil {
		return Platform{}, err
	}
	lines := nonEmptyLines(string(out))
	if len(lines) < 2 {
		return Platform{}, fmt.Errorf("cannot detect platform from output: %q", string(out))
	}
	return Platform{OS: normalizeOS(lines[0]), Arch: normalizeArch(lines[1])}, nil
}

func (i remoteInstaller) Run(ctx context.Context, script string) error {
	return i.runner.Run(ctx, "ssh", i.host, "sh -lc "+shellQuote(script))
}

func (i remoteInstaller) Output(ctx context.Context, script string) ([]byte, error) {
	return i.runner.Output(ctx, "ssh", i.host, "sh -lc "+shellQuote(script))
}

func (i remoteInstaller) Put(ctx context.Context, source, destination string) error {
	dir := filepath.Dir(destination)
	base := filepath.Base(destination)
	if dir == "." || dir == "" {
		dir = "."
	}
	tmpRemote := dir + "/.gx-put-" + fmt.Sprintf("%d", time.Now().UnixNano()) + "-" + base
	if err := i.runner.Run(ctx, "scp", source, i.host+":"+tmpRemote); err != nil {
		_ = i.Run(ctx, "rm -f "+shellQuote(tmpRemote))
		return err
	}
	script := "set -e; mkdir -p " + shellQuote(dir) + "; mv -f " + shellQuote(tmpRemote) + " " + shellQuote(destination)
	if err := i.Run(ctx, script); err != nil {
		_ = i.Run(ctx, "rm -f "+shellQuote(tmpRemote))
		return err
	}
	return nil
}
