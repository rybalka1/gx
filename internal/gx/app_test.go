package gx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeRunner struct {
	outputs       map[string]string
	errs          map[string]error
	runs          []string
	calls         []string
	captureErrors []error
	captureStderr []string
	captureCalls  int
	outputFunc    func(string) (string, error)
	runFunc       func(string) error
}

func (r *fakeRunner) RunCapture(_ context.Context, name string, args ...string) (string, error) {
	key := commandKey(name, args...)
	r.runs = append(r.runs, key)
	r.calls = append(r.calls, key)
	index := r.captureCalls
	r.captureCalls++
	var stderr string
	if index < len(r.captureStderr) {
		stderr = r.captureStderr[index]
	}
	if index < len(r.captureErrors) {
		return stderr, r.captureErrors[index]
	}
	return stderr, nil
}

func (r *fakeRunner) Run(_ context.Context, name string, args ...string) error {
	key := commandKey(name, args...)
	r.runs = append(r.runs, key)
	r.calls = append(r.calls, key)
	if r.runFunc != nil {
		if err := r.runFunc(key); err != nil {
			return err
		}
	}
	return r.errs[key]
}

func (r *fakeRunner) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	key := commandKey(name, args...)
	r.calls = append(r.calls, key)
	if r.outputFunc != nil {
		if output, err := r.outputFunc(key); output != "" || err != nil {
			return []byte(output), err
		}
	}
	if err := r.errs[key]; err != nil {
		return nil, err
	}
	out, ok := r.outputs[key]
	if !ok {
		return nil, errors.New("unexpected command: " + key)
	}
	return []byte(out), nil
}

func (r *fakeRunner) hasRun(key string) bool {
	for _, run := range r.runs {
		if run == key {
			return true
		}
	}
	return false
}

func (r *fakeRunner) hasRunPrefix(prefix string) bool {
	for _, run := range r.runs {
		if strings.HasPrefix(run, prefix) {
			return true
		}
	}
	return false
}

func commandKey(name string, args ...string) string {
	return strings.Join(append([]string{name}, args...), "\x00")
}

func remoteShellKey(host, script string) string {
	return commandKey("ssh", host, "sh -lc "+shellQuote(script))
}

func testConfig() Config {
	cfg := DefaultConfig()
	cfg.Assets = map[Platform]Asset{
		{OS: "linux", Arch: "x86_64"}: {URL: "https://example.invalid/zmx.tar.gz", SHA256: strings.Repeat("a", 64), BinarySHA256: strings.Repeat("b", 64)},
	}
	return cfg
}

func testApp(t *testing.T, runner *fakeRunner) (*App, *bytes.Buffer, *bytes.Buffer) {
	t.Helper()
	cache, err := NewAssetCache(t.TempDir(), http.DefaultClient, true)
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	companion, err := NewCompanion(runner, testConfig(), cache, &stdout, &stderr)
	if err != nil {
		t.Fatal(err)
	}
	return newTestApp(&stdout, &stderr, companion, cache), &stdout, &stderr
}

func TestHelp(t *testing.T) {
	app, stdout, _ := testApp(t, &fakeRunner{})
	if err := app.Run(context.Background(), []string{"help"}); err != nil {
		t.Fatal(err)
	}
	help := stdout.String()
	if !strings.Contains(help, "gx install [host]") {
		t.Fatalf("help = %q", help)
	}
	if !strings.Contains(help, "gx host add") {
		t.Fatalf("help missing host commands: %q", help)
	}
	if !strings.Contains(help, "gx [a]ttach [--host <ssh-host>] [session]") {
		t.Fatalf("help missing local/remote attach contract: %q", help)
	}
	if !strings.Contains(help, "gx root [--host <ssh-host>] [--no-auto-install] [number]") {
		t.Fatalf("help missing root command: %q", help)
	}
	if !strings.Contains(help, "gx --version") || !strings.Contains(help, "gx -V") {
		t.Fatalf("help missing gx version flags: %q", help)
	}
	if !strings.Contains(help, "gx status") {
		t.Fatalf("help missing status command: %q", help)
	}
	for _, want := range []string{"--labels", "--shell bash|zsh|fish", "--env-hook|--remove-env-hook", "gx list [host] [--short]", "gx doctor [host] [--sessions]", "gx completions bash|zsh|fish"} {
		if !strings.Contains(help, want) {
			t.Errorf("help missing %q", want)
		}
	}
}

func TestGXVersionFlags(t *testing.T) {
	for _, flag := range []string{"--version", "-V"} {
		app, stdout, _ := testApp(t, &fakeRunner{})
		if err := app.Run(context.Background(), []string{flag}); err != nil {
			t.Fatal(err)
		}
		if got := strings.TrimSpace(stdout.String()); got != "gx "+GXVersion {
			t.Fatalf("%s = %q, want %q", flag, got, "gx "+GXVersion)
		}
	}
}

func TestStatusPrintsLocalSnapshot(t *testing.T) {
	app, stdout, _ := testApp(t, &fakeRunner{})
	if err := app.Run(context.Background(), []string{"status"}); err != nil {
		t.Fatal(err)
	}
	got := stdout.String()
	if !strings.Contains(got, "gx: "+GXVersion) {
		t.Fatalf("missing gx version: %q", got)
	}
	if !strings.Contains(got, "pinned zmx: 1.0.2") {
		t.Fatalf("missing pinned zmx: %q", got)
	}
	if !strings.Contains(got, "cache: ") {
		t.Fatalf("missing cache path: %q", got)
	}
	if !strings.Contains(got, "zmx: missing or not runnable") {
		t.Fatalf("missing zmx line: %q", got)
	}

	installed, stdout, _ := testApp(t, &fakeRunner{
		outputs: map[string]string{
			commandKey("sh", "-lc", `"$HOME/.local/bin/zmx" version`): "zmx\t\t0.7.0\n",
		},
	})
	if err := installed.Run(context.Background(), []string{"status"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "zmx: 0.7.0") {
		t.Fatalf("installed zmx line = %q", stdout.String())
	}

	if err := app.Run(context.Background(), []string{"status", "server"}); err == nil || !strings.Contains(err.Error(), "takes no arguments") {
		t.Fatalf("status extra args error = %v", err)
	}
}

func TestGuideShowsRussianManual(t *testing.T) {
	for _, commandName := range []string{"guide", "--guide"} {
		app, stdout, _ := testApp(t, &fakeRunner{})
		if err := app.Run(context.Background(), []string{commandName, "команды"}); err != nil {
			t.Fatal(err)
		}
		for _, command := range []string{"zmx attach", "zmx run", "zmx send", "zmx print", "zmx write", "zmx set", "zmx clear"} {
			if !strings.Contains(stdout.String(), command) {
				t.Errorf("%s missing %q", commandName, command)
			}
		}
	}
}

type fakeExitError struct {
	code int
}

func (e fakeExitError) Error() string { return fmt.Sprintf("exit status %d", e.code) }
func (e fakeExitError) ExitCode() int { return e.code }

func TestAttachUsesOneSSHWithoutProbe(t *testing.T) {
	runner := &fakeRunner{}
	app, _, _ := testApp(t, runner)
	if err := app.Run(context.Background(), []string{"server", "main"}); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 1 || !strings.HasPrefix(runner.calls[0], "ssh\x00-tt\x00server\x00") {
		t.Fatalf("calls = %v", runner.calls)
	}
	if !strings.Contains(runner.calls[0], "gx install server") {
		t.Fatalf("missing install hint: %v", runner.calls)
	}
}

func TestBareGXCreatesFirstFreeLocalUserSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	runner := &fakeRunner{outputFunc: func(key string) (string, error) {
		if strings.Contains(key, "list --short") {
			return "z.user.1\nz.user.3\nz.root.2\n", nil
		}
		return "", nil
	}}
	app, _, _ := testApp(t, runner)
	if err := app.Run(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	want := commandKey(filepath.Join(home, ".local", "bin", "zmx"), "attach", "z.user.2")
	if !runner.hasRun(want) {
		t.Fatalf("missing local auto attach %q: %v", want, runner.calls)
	}
}

func TestRemoteShorthandWithoutSessionListsThenAttachesDirectly(t *testing.T) {
	runner := &fakeRunner{outputFunc: func(key string) (string, error) {
		if strings.Contains(key, "list --short") {
			return "z.user.1\nz.user.3\nz.root.2\n", nil
		}
		return "", nil
	}}
	app, _, _ := testApp(t, runner)
	if err := app.Run(context.Background(), []string{"server"}); err != nil {
		t.Fatal(err)
	}
	if runner.captureCalls != 0 || len(runner.calls) != 2 {
		t.Fatalf("calls = %v, captureCalls = %d", runner.calls, runner.captureCalls)
	}
	if !strings.Contains(runner.calls[0], "list --short") {
		t.Fatalf("first call is not session list: %v", runner.calls)
	}
	if !strings.HasPrefix(runner.calls[1], "ssh\x00-tt\x00server\x00") || !strings.Contains(runner.calls[1], "z.user.2") {
		t.Fatalf("interactive auto attach = %q", runner.calls[1])
	}
}

func TestAttachPassesCommandAndArguments(t *testing.T) {
	runner := &fakeRunner{}
	app, _, _ := testApp(t, runner)
	if err := app.Run(context.Background(), []string{"a", "--host", "server", "admin", "sudo", "-i"}); err != nil {
		t.Fatal(err)
	}
	if runner.captureCalls != 1 {
		t.Fatalf("attach attempts = %d", runner.captureCalls)
	}
	call := runner.calls[0]
	for _, want := range []string{"attach", "'admin'", "'sudo'", "'-i'"} {
		if !strings.Contains(call, want) {
			t.Fatalf("attach command missing %q: %s", want, call)
		}
	}
}

func TestAttachDelimiterPreservesGXFlagForCommand(t *testing.T) {
	options, err := parseAttachArgs([]string{"--host", "server", "main", "--", "tool", "--no-auto-install"})
	if err != nil {
		t.Fatal(err)
	}
	if !options.AutoInstall || options.Target != (SessionTarget{Host: "server", Session: "main"}) || strings.Join(options.Command, " ") != "tool --no-auto-install" {
		t.Fatalf("options=%#v", options)
	}
}

func TestAttachDelimiterAllowsCommandWithDefaultSession(t *testing.T) {
	options, err := parseAttachArgs([]string{"--host", "server", "--", "sudo", "-i"})
	if err != nil {
		t.Fatal(err)
	}
	if options.Target != (SessionTarget{Host: "server"}) || strings.Join(options.Command, " ") != "sudo -i" {
		t.Fatalf("options=%#v", options)
	}
}

func TestAttachDefaultsLocalAndRemoteShorthandDefaultsRemote(t *testing.T) {
	local, err := parseAttachArgs([]string{"project", "vim", "README.md"})
	if err != nil {
		t.Fatal(err)
	}
	if local.Target != (SessionTarget{Session: "project"}) || strings.Join(local.Command, " ") != "vim README.md" {
		t.Fatalf("local=%#v", local)
	}
	remote, err := parseRemoteAttachArgs([]string{"server", "--", "vim", "README.md"})
	if err != nil {
		t.Fatal(err)
	}
	if remote.Target != (SessionTarget{Host: "server"}) || strings.Join(remote.Command, " ") != "vim README.md" {
		t.Fatalf("remote=%#v", remote)
	}
}

func TestParseAttachRejectsInvalidHostOptions(t *testing.T) {
	for _, args := range [][]string{{"--host"}, {"--host", "one", "--host", "two"}, {"--host", "-bad"}} {
		if _, err := parseAttachArgs(args); err == nil {
			t.Errorf("parseAttachArgs(%v) succeeded", args)
		}
	}
}

func TestAttachAutoInstallsMissingZMXAndRetriesOnce(t *testing.T) {
	archive := testZMXArchive(t, []byte("fake-zmx"))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(archive)
	}))
	defer server.Close()
	cfg := testConfig()
	cfg.Assets[Platform{OS: "linux", Arch: "x86_64"}] = testPinnedAsset(server.URL, archive, []byte("fake-zmx"))
	cache, _ := NewAssetCache(t.TempDir(), server.Client(), false)
	runner := &fakeRunner{
		captureErrors: []error{fakeExitError{code: 127}, nil},
		captureStderr: []string{"__GX_TEST_MISSING__\nzmx is not installed; run: gx install server\n", ""},
		outputs: map[string]string{
			remoteShellKey("server", ownershipScript()):                "empty\n",
			remoteShellKey("server", "uname -s && uname -m"):           "Linux\nx86_64\n",
			remoteShellKey("server", `"$HOME/.local/bin/zmx" version`): "zmx\t\t1.0.2\n",
		},
	}
	runner.outputFunc = func(key string) (string, error) {
		if strings.Contains(key, `.zmx-1.0.2-`) && strings.Contains(key, `version`) {
			return "zmx\t\t1.0.2\n", nil
		}
		return "", nil
	}
	var stdout, stderr bytes.Buffer
	companion, _ := NewCompanion(runner, cfg, cache, &stdout, &stderr)
	companion.missingMarker = func() string { return "__GX_TEST_MISSING__" }
	app := newTestApp(&stdout, &stderr, companion, cache)

	if err := app.Run(context.Background(), []string{"server", "main", "vim", "README.md"}); err != nil {
		t.Fatal(err)
	}
	if runner.captureCalls != 2 {
		t.Fatalf("attach attempts = %d, want 2", runner.captureCalls)
	}
	for _, call := range []string{runner.calls[0], runner.calls[len(runner.calls)-1]} {
		if !strings.Contains(call, "vim") || !strings.Contains(call, "README.md") {
			t.Fatalf("command was not preserved across retry: %s", call)
		}
	}
	if !runner.hasRunPrefix("scp\x00") {
		t.Fatalf("auto-install did not upload zmx: %v", runner.runs)
	}
	if !strings.Contains(stderr.String(), "installing pinned zmx") {
		t.Fatalf("stderr = %q", stderr.String())
	}
}

func TestAttachDoesNotInstallOnOtherSSHFailure(t *testing.T) {
	runner := &fakeRunner{
		captureErrors: []error{fakeExitError{code: 255}},
		captureStderr: []string{"permission denied\n"},
	}
	app, _, _ := testApp(t, runner)
	err := app.Run(context.Background(), []string{"server", "main"})
	if err == nil || !strings.Contains(err.Error(), "attach server") {
		t.Fatalf("error = %v", err)
	}
	if runner.hasRunPrefix("scp\x00") {
		t.Fatalf("unexpected install: %v", runner.runs)
	}
}

func TestAttachDoesNotInstallForUntrustedMissingText(t *testing.T) {
	runner := &fakeRunner{
		captureErrors: []error{fakeExitError{code: 127}},
		captureStderr: []string{"zmx is not installed\n"},
	}
	app, _, _ := testApp(t, runner)
	app.companion.missingMarker = func() string { return "__GX_TEST_MISSING__" }
	err := app.Run(context.Background(), []string{"server", "main"})
	if err == nil || errors.Is(err, errZMXMissing) {
		t.Fatalf("error = %v", err)
	}
	if runner.hasRunPrefix("scp\x00") {
		t.Fatalf("unexpected install: %v", runner.runs)
	}
}

func TestAttachNoAutoInstallFlag(t *testing.T) {
	runner := &fakeRunner{
		captureErrors: []error{fakeExitError{code: 127}},
		captureStderr: []string{"__GX_TEST_MISSING__\nzmx is not installed; run: gx install server\n"},
	}
	app, _, _ := testApp(t, runner)
	app.companion.missingMarker = func() string { return "__GX_TEST_MISSING__" }
	err := app.Run(context.Background(), []string{"server", "main", "--no-auto-install"})
	if !errors.Is(err, errZMXMissing) {
		t.Fatalf("error = %v", err)
	}
	if runner.captureCalls != 1 || runner.hasRunPrefix("scp\x00") {
		t.Fatalf("calls = %v", runner.calls)
	}
}

func TestLegacyCommandsAreRejected(t *testing.T) {
	app, _, _ := testApp(t, &fakeRunner{})
	for _, args := range [][]string{{"bootstrap", "server"}, {"--upgrade-zmx", "server"}} {
		err := app.Run(context.Background(), args)
		if err == nil || !strings.Contains(err.Error(), "legacy command removed") {
			t.Fatalf("Run(%v) error = %v", args, err)
		}
	}
}

func TestCachePath(t *testing.T) {
	app, stdout, _ := testApp(t, &fakeRunner{})
	if err := app.Run(context.Background(), []string{"cache", "path"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "gx/zmx") {
		t.Fatalf("path = %q", stdout.String())
	}
}

func TestHostCommandNotAttach(t *testing.T) {
	app, _, _ := testApp(t, &fakeRunner{})
	app.sshConfig = NewSSHConfigManager(filepath.Join(t.TempDir(), "config"))
	err := app.Run(context.Background(), []string{"host"})
	if err == nil || !strings.Contains(err.Error(), "host requires") {
		t.Fatalf("error = %v", err)
	}
}

func TestHostAddListShowRemove(t *testing.T) {
	app, stdout, _ := testApp(t, &fakeRunner{})
	path := filepath.Join(t.TempDir(), "config")
	app.sshConfig = NewSSHConfigManager(path)

	if err := app.Run(context.Background(), []string{"host", "add", "server", "--hostname", "192.0.2.10", "--user", "alice"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "updated "+path) {
		t.Fatalf("stdout=%q", stdout.String())
	}
	stdout.Reset()

	if err := app.Run(context.Background(), []string{"host", "list"}); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(stdout.String()) != "server" {
		t.Fatalf("list=%q", stdout.String())
	}
	stdout.Reset()

	if err := app.Run(context.Background(), []string{"host", "show", "server"}); err != nil {
		t.Fatal(err)
	}
	show := stdout.String()
	if !strings.Contains(show, "Host server") || !strings.Contains(show, "HostName 192.0.2.10") || !strings.Contains(show, "User alice") {
		t.Fatalf("show=%q", show)
	}
	stdout.Reset()

	if err := app.Run(context.Background(), []string{"host", "add", "server", "--hostname", "192.0.2.10", "--user", "alice", "--dry-run"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "no changes") {
		t.Fatalf("dry-run idempotent=%q", stdout.String())
	}
	stdout.Reset()

	if err := app.Run(context.Background(), []string{"host", "remove", "server", "--yes"}); err != nil {
		t.Fatal(err)
	}
	hosts, err := app.sshConfig.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 0 {
		t.Fatalf("hosts=%v", hosts)
	}
}

func TestHostAdoptViaCLI(t *testing.T) {
	app, _, _ := testApp(t, &fakeRunner{})
	path := filepath.Join(t.TempDir(), "config")
	if err := os.WriteFile(path, []byte("Host server\n    HostName 192.0.2.10\n    User bob\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app.sshConfig = NewSSHConfigManager(path)

	err := app.Run(context.Background(), []string{"host", "add", "server", "--hostname", "192.0.2.10"})
	if err == nil || !strings.Contains(err.Error(), "--adopt") {
		t.Fatalf("error = %v", err)
	}
	if err := app.Run(context.Background(), []string{"host", "add", "server", "--hostname", "192.0.2.10", "--adopt", "--yes"}); err != nil {
		t.Fatal(err)
	}
	entry, err := app.sshConfig.Show("server")
	if err != nil {
		t.Fatal(err)
	}
	if entry.User != "bob" {
		t.Fatalf("entry=%+v", entry)
	}
}

func TestReservedCommandsNotAttach(t *testing.T) {
	app, _, _ := testApp(t, &fakeRunner{})
	tests := map[string]string{
		"init": "init is not part of gx",
	}
	for command, want := range tests {
		err := app.Run(context.Background(), []string{command})
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("%s error = %v, want %q", command, err, want)
		}
	}
}

func TestHostRemoveRejectsFieldFlags(t *testing.T) {
	app, _, _ := testApp(t, &fakeRunner{})
	path := filepath.Join(t.TempDir(), "config")
	content := strings.Join([]string{sshManagedBegin, "Host server", "    HostName 192.0.2.10", sshManagedEnd, ""}, "\n")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	app.sshConfig = NewSSHConfigManager(path)
	err := app.Run(context.Background(), []string{"host", "remove", "server", "--hostname", "1.2.3.4", "--yes"})
	if err == nil || !strings.Contains(err.Error(), "flag provided but not defined") && !strings.Contains(err.Error(), "host remove") {
		t.Fatalf("error = %v", err)
	}
}

func TestHostAddRejectsControlCharactersInFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	app, _, _ := testApp(t, &fakeRunner{})
	app.sshConfig = NewSSHConfigManager(path)

	err := app.Run(context.Background(), []string{
		"host", "add", "server",
		"--hostname", "203.0.113.1\n    ProxyCommand id > /tmp/gx-pwned",
	})
	if err == nil || !strings.Contains(err.Error(), "ssh HostName cannot contain control characters") {
		t.Fatalf("error = %v", err)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Fatalf("expected no ssh config write, stat: %v", statErr)
	}
}

var _ Runner = (*fakeRunner)(nil)
var _ io.Writer = (*bytes.Buffer)(nil)

func TestAttachLabelsAndDelimiter(t *testing.T) {
	for _, args := range [][]string{
		{"--host", "server", "project", "--labels", "env=dev", "--", "tool", "--labels", "literal"},
	} {
		got, err := parseAttachArgs(args)
		if err != nil || got.Target.Host != "server" || got.Target.Session != "project" || got.Target.Labels != "env=dev" || strings.Join(got.Command, "|") != "tool|--labels|literal" {
			t.Fatalf("parsed %+v: %v", got, err)
		}
	}
	got, err := parseRemoteAttachArgs([]string{"server", "project", "--labels", "env=prod", "--", "tool", "--host", "literal"})
	if err != nil || got.Target.Labels != "env=prod" || strings.Join(got.Command, "|") != "tool|--host|literal" {
		t.Fatalf("shorthand %+v: %v", got, err)
	}
}

func TestListShortDispatch(t *testing.T) {
	for _, args := range [][]string{{"list", "--short"}, {"list", "server", "--short"}} {
		runner := &fakeRunner{}
		app, _, _ := testApp(t, runner)
		if err := app.Run(t.Context(), args); err != nil {
			t.Fatal(err)
		}
		if len(runner.runs) != 1 || !strings.Contains(runner.runs[0], "list --short") {
			t.Fatalf("wrong dispatch: %q", runner.runs)
		}
		if len(args) == 3 && !strings.HasPrefix(runner.runs[0], "ssh\x00server\x00") {
			t.Fatal(runner.runs)
		}
	}
}

func TestDoctorSessionsDispatch(t *testing.T) {
	runner := &fakeRunner{outputFunc: func(key string) (string, error) {
		switch {
		case strings.Contains(key, "list --short"):
			return "GX_PREFIX=p.\nGX_CURRENT=\np.project\n", nil
		case strings.Contains(key, "print-env"):
			return "KEY=value", nil
		case strings.HasSuffix(key, " version"):
			return "zmx 1.0.2", nil
		case strings.Contains(key, "echo unmanaged"):
			return "managed", nil
		default:
			return "inspection", nil
		}
	}}
	app, out, _ := testApp(t, runner)
	if err := app.Run(t.Context(), []string{"doctor", "--sessions"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "p.project print-env: available") {
		t.Fatal(out.String())
	}
}
