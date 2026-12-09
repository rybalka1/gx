package gx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

type markedExitError struct {
	code int
	text string
}

func (e markedExitError) Error() string { return e.text }
func (e markedExitError) ExitCode() int { return e.code }

func TestParseRootArgs(t *testing.T) {
	tests := []struct {
		name string
		args []string
		want rootArgs
	}{
		{name: "defaults", want: rootArgs{AutoInstall: true}},
		{name: "number", args: []string{"7"}, want: rootArgs{Number: 7, AutoInstall: true}},
		{name: "flags before number", args: []string{"--host", "server", "--no-auto-install", "9"}, want: rootArgs{Host: "server", Number: 9}},
		{name: "flags after number", args: []string{"11", "--host", "server"}, want: rootArgs{Host: "server", Number: 11, AutoInstall: true}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseRootArgs(test.args)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("parseRootArgs(%v) = %#v, want %#v", test.args, got, test.want)
			}
		})
	}
}

func TestParseRootArgsRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		args []string
		want string
	}{
		{args: []string{"0"}, want: "root session number must be a positive integer"},
		{args: []string{"-1"}, want: "root session number must be a positive integer"},
		{args: []string{"abc"}, want: "root session number must be a positive integer"},
		{args: []string{"1", "2"}, want: "root accepts at most one session number"},
		{args: []string{"--host"}, want: "root --host requires a value"},
		{args: []string{"--host", "--no-auto-install"}, want: "root --host requires a value"},
		{args: []string{"--host", "one", "--host", "two"}, want: "root accepts --host at most once"},
		{args: []string{"--wat"}, want: "unknown root option"},
	}
	for _, test := range tests {
		_, err := parseRootArgs(test.args)
		if err == nil || !strings.Contains(err.Error(), test.want) {
			t.Errorf("parseRootArgs(%v) error = %v, want %q", test.args, err, test.want)
		}
	}
}

func TestNextRootSessionUsesFirstExactGap(t *testing.T) {
	names := []string{"z.root.1", "z.root.3", "z.root.01", "z.root.0", "z.root.x", "other"}
	name, exists := nextRootSession(names, 0)
	if name != "z.root.2" || exists {
		t.Fatalf("nextRootSession(auto) = %q, %v", name, exists)
	}
	name, exists = nextRootSession(names, 3)
	if name != "z.root.3" || !exists {
		t.Fatalf("nextRootSession(3) = %q, %v", name, exists)
	}
	name, exists = nextRootSession(names, 8)
	if name != "z.root.8" || exists {
		t.Fatalf("nextRootSession(8) = %q, %v", name, exists)
	}
}

func TestRootExistingSessionSkipsSudo(t *testing.T) {
	for _, host := range []string{"", "server"} {
		name := "local"
		if host != "" {
			name = "remote"
		}
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			runner := &fakeRunner{outputFunc: func(key string) (string, error) {
				if strings.Contains(key, "list --short") {
					return "z.root.4\n", nil
				}
				return "", nil
			}}
			app, _, _ := testApp(t, runner)
			args := []string{"root", "4"}
			if host != "" {
				args = []string{"root", "4", "--host", host}
			}
			if err := app.Run(context.Background(), args); err != nil {
				t.Fatal(err)
			}
			for _, call := range runner.calls {
				if strings.Contains(call, "sudo") {
					t.Fatalf("reattach invoked sudo: %v", runner.calls)
				}
			}
			if host == "" {
				want := commandKey(filepath.Join(home, ".local", "bin", "zmx"), "attach", "z.root.4")
				if !runner.hasRun(want) {
					t.Fatalf("missing local attach %q: %v", want, runner.calls)
				}
			} else if runner.captureCalls != 0 || !strings.HasPrefix(runner.calls[len(runner.calls)-1], "ssh\x00-tt\x00server\x00") {
				t.Fatalf("missing remote attach: %v", runner.calls)
			}
		})
	}
}

func TestRootRemoteUsesDirectInteractiveRunnerForSudoInput(t *testing.T) {
	runner := &fakeRunner{outputFunc: func(key string) (string, error) {
		if strings.Contains(key, "list --short") {
			return "\n", nil
		}
		return "", nil
	}}
	app, _, _ := testApp(t, runner)
	if err := app.Run(context.Background(), []string{"root", "--host", "server", "9"}); err != nil {
		t.Fatal(err)
	}
	if runner.captureCalls != 0 {
		t.Fatalf("root attach used capture path: %v", runner.calls)
	}
	call := runner.calls[len(runner.calls)-1]
	if !strings.HasPrefix(call, "ssh\x00-tt\x00server\x00") || !strings.Contains(call, "z.root.9") || !strings.Contains(call, "sudo --preserve-env") {
		t.Fatalf("interactive root attach = %q", call)
	}
}

func TestRootDirectExit127RequiresTrustedMissingProbe(t *testing.T) {
	const marker = "__GX_ROOT_DIRECT_MISSING__"
	listAttempts := 0
	runner := &fakeRunner{
		outputFunc: func(key string) (string, error) {
			if strings.Contains(key, "list --short") {
				listAttempts++
				if listAttempts == 1 {
					return "\n", nil
				}
				return "", &processOutputError{Name: "sh", Stderr: marker, Err: fakeExitError{code: 127}}
			}
			return "", fmt.Errorf("unexpected command: %s", key)
		},
		runFunc: func(key string) error {
			if strings.HasPrefix(key, "ssh\x00-tt\x00server\x00") {
				return fakeExitError{code: 127}
			}
			return nil
		},
	}
	app, _, _ := testApp(t, runner)
	app.companion.missingMarker = func() string { return marker }
	err := app.Run(context.Background(), []string{"root", "--host", "server", "--no-auto-install", "10"})
	if !errors.Is(err, errZMXMissing) {
		t.Fatalf("error = %v, want errZMXMissing", err)
	}
	if listAttempts != 2 || runner.captureCalls != 0 || runner.hasRunPrefix("scp\x00") {
		t.Fatalf("listAttempts=%d captureCalls=%d calls=%v", listAttempts, runner.captureCalls, runner.calls)
	}
}

func TestRootCreatesSessionWithExactCommand(t *testing.T) {
	if strings.Contains(rootShellCommand, "sleep 0.1") {
		t.Fatalf("root shell command has an unsynchronized startup delay: %q", rootShellCommand)
	}
	tests := []struct {
		name     string
		host     string
		args     []string
		sessions string
		wantName string
	}{
		{name: "local first gap", args: []string{"root"}, sessions: "z.root.1\nz.root.3\nother\n", wantName: "z.root.2"},
		{name: "remote explicit", host: "server", args: []string{"root", "8", "--host", "server"}, sessions: "z.root.1\n", wantName: "z.root.8"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			runner := &fakeRunner{outputFunc: func(key string) (string, error) {
				if strings.Contains(key, "list --short") {
					return test.sessions, nil
				}
				return "", nil
			}}
			app, _, _ := testApp(t, runner)
			if err := app.Run(context.Background(), test.args); err != nil {
				t.Fatal(err)
			}
			if test.host == "" {
				call := strings.Split(runner.calls[len(runner.calls)-1], "\x00")
				if len(call) != 6 || call[0] != filepath.Join(home, ".local/bin/zmx") || call[1] != "attach" || call[2] != test.wantName || call[3] != "sh" || call[4] != "-lc" || !strings.Contains(call[5], "exec sudo --preserve-env=ZMX_SESSION,ZMX_HOME,ZMX_DIR -i") {
					t.Fatalf("unexpected root attach: %q", call)
				}
			} else {
				call := runner.calls[len(runner.calls)-1]
				if !strings.HasPrefix(call, "ssh\x00-tt\x00server\x00") || !strings.Contains(call, test.wantName) || !strings.Contains(call, "sudo --preserve-env=ZMX_SESSION,ZMX_HOME,ZMX_DIR -i") {
					t.Fatalf("remote root attach = %q", call)
				}
			}
		})
	}
}

func TestRootAutoInstallsMissingZMXAndRetriesOnce(t *testing.T) {
	for _, host := range []string{"", "server"} {
		name := "local"
		if host != "" {
			name = "remote"
		}
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			archive := testZMXArchive(t, []byte("fake-zmx"))
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write(archive)
			}))
			defer server.Close()
			cfg := testConfig()
			cfg.Assets[Platform{OS: "linux", Arch: "x86_64"}] = testPinnedAsset(server.URL, archive, []byte("fake-zmx"))
			cache, err := NewAssetCache(t.TempDir(), server.Client(), false)
			if err != nil {
				t.Fatal(err)
			}
			const marker = "__GX_ROOT_MISSING__"
			listAttempts := 0
			runner := &fakeRunner{outputs: map[string]string{}}
			if host == "" {
				runner.outputs[commandKey("sh", "-lc", ownershipScript())] = "empty\n"
				runner.outputs[commandKey("sh", "-lc", `"$HOME/.local/bin/zmx" version`)] = "zmx\t\t1.0.2\n"
			} else {
				runner.outputs[remoteShellKey(host, ownershipScript())] = "empty\n"
				runner.outputs[remoteShellKey(host, "uname -s && uname -m")] = "Linux\nx86_64\n"
				runner.outputs[remoteShellKey(host, `"$HOME/.local/bin/zmx" version`)] = "zmx\t\t1.0.2\n"
			}
			runner.outputFunc = func(key string) (string, error) {
				if strings.Contains(key, "list --short") {
					listAttempts++
					if listAttempts == 1 {
						return "", &processOutputError{Name: "sh", Stderr: marker, Err: fakeExitError{code: 127}}
					}
					return "\n", nil
				}
				if strings.Contains(key, `.zmx-1.0.2-`) && strings.Contains(key, "version") {
					return "zmx\t\t1.0.2\n", nil
				}
				return "", nil
			}
			var stdout, stderr bytes.Buffer
			companion, err := NewCompanion(runner, cfg, cache, &stdout, &stderr)
			if err != nil {
				t.Fatal(err)
			}
			companion.missingMarker = func() string { return marker }
			app := newTestApp(&stdout, &stderr, companion, cache)
			args := []string{"root", "6"}
			if host != "" {
				args = []string{"root", "6", "--host", host}
			}
			if err := app.Run(context.Background(), args); err != nil {
				t.Fatal(err)
			}
			if listAttempts != 2 {
				t.Fatalf("list attempts = %d, want 2", listAttempts)
			}
			if !strings.Contains(stdout.String(), "installed zmx 1.0.2") {
				t.Fatalf("stdout = %q", stdout.String())
			}
			wantMessage := "gx: zmx is missing locally; installing pinned zmx"
			if host != "" {
				wantMessage = "gx: zmx is missing on server; installing pinned zmx"
			}
			if !strings.Contains(stderr.String(), wantMessage) {
				t.Fatalf("stderr = %q, want %q", stderr.String(), wantMessage)
			}
		})
	}
}

func TestRootMissingFallbackPolicy(t *testing.T) {
	const marker = "__GX_ROOT_MISSING__"
	tests := []struct {
		name        string
		args        []string
		err         error
		wantMissing bool
	}{
		{name: "disabled", args: []string{"root", "--host", "server", "--no-auto-install"}, err: &processOutputError{Name: "sh", Stderr: marker, Err: fakeExitError{code: 127}}, wantMissing: true},
		{name: "wrong exit code", args: []string{"root", "--host", "server"}, err: &processOutputError{Name: "sh", Stderr: marker, Err: fakeExitError{code: 255}}},
		{name: "marker mismatch", args: []string{"root", "--host", "server"}, err: &processOutputError{Name: "sh", Stderr: "other error", Err: fakeExitError{code: 127}}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			runner := &fakeRunner{outputFunc: func(key string) (string, error) {
				if strings.Contains(key, "list --short") {
					return "", test.err
				}
				return "", fmt.Errorf("unexpected command: %s", key)
			}}
			app, _, _ := testApp(t, runner)
			app.companion.missingMarker = func() string { return marker }
			err := app.Run(context.Background(), test.args)
			if test.wantMissing {
				if !errors.Is(err, errZMXMissing) {
					t.Fatalf("error = %v, want errZMXMissing", err)
				}
			} else if err == nil || errors.Is(err, errZMXMissing) {
				t.Fatalf("error = %v", err)
			}
			if len(runner.calls) != 1 || runner.hasRunPrefix("scp\x00") {
				t.Fatalf("fallback installed unexpectedly: %v", runner.calls)
			}
		})
	}
}

func TestRootBootstrapWaitsForOwnClient(t *testing.T) {
	for _, ready := range []bool{false, true} {
		t.Run(fmt.Sprint(ready), func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("ZMX_HOME", home)
			t.Setenv("ZMX_DIR", filepath.Join(home, "sockets"))
			t.Setenv("ZMX_SESSION", "p.z.root.1")
			t.Setenv("ZMX_SESSION_PREFIX", "p.")
			bin := filepath.Join(home, ".local/bin")
			os.MkdirAll(bin, 0755)
			t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
			clients := "0"
			if ready {
				clients = "1"
			}
			files := map[string]string{
				"zmx": `#!/bin/sh
 test -z "${ZMX_SESSION:-}" && test -z "${ZMX_SESSION_PREFIX:-}" || exit 9
 if test -f "$HOME/probed"; then printf 'name=p.z.root.1\tpid=10\tclients=` + clients + `\n'; else touch "$HOME/probed"; printf 'name=other\tpid=11\tclients=3\n'; fi
`,
				"sudo": `#!/bin/sh
 test -f "$HOME/probed" || exit 8
 printf '%s\n' "$ZMX_HOME" "$ZMX_DIR" "$ZMX_SESSION" "$@" > "$HOME/sudo-call"
`,
				"date": `#!/bin/sh
 if test -f "$HOME/date-called"; then echo 132; else touch "$HOME/date-called"; echo 100; fi
`,
			}
			if ready {
				delete(files, "date")
			}
			for name, content := range files {
				if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0755); err != nil {
					t.Fatal(err)
				}
			}
			out, err := exec.Command("sh", "-c", rootShellCommand).CombinedOutput()
			data, readErr := os.ReadFile(filepath.Join(home, "sudo-call"))
			if ready {
				want := home + "\n" + filepath.Join(home, "sockets") + "\np.z.root.1\n--preserve-env=ZMX_SESSION,ZMX_HOME,ZMX_DIR\n-i\n"
				if err != nil || readErr != nil || string(data) != want {
					t.Fatalf("bootstrap: %s %v, sudo=%q %v", out, err, data, readErr)
				}
			} else if err == nil || !os.IsNotExist(readErr) || !strings.Contains(string(out), "no attached terminal client within 30 seconds") {
				t.Fatalf("sudo ran without own client: %s %v %q", out, err, data)
			}
		})
	}
}
