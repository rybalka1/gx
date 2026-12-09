package gx

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteInstallUsesCacheAndInstaller(t *testing.T) {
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
	runner := &fakeRunner{outputs: map[string]string{
		remoteShellKey("server", ownershipScript()):                "empty\n",
		remoteShellKey("server", "uname -s && uname -m"):           "Linux\nx86_64\n",
		remoteShellKey("server", `"$HOME/.local/bin/zmx" version`): "zmx\t\t1.0.2\n",
	}}
	runner.outputFunc = func(key string) (string, error) {
		if strings.Contains(key, `.zmx-1.0.2-`) && strings.Contains(key, `version`) {
			return "zmx\t\t1.0.2\n", nil
		}
		return "", nil
	}
	var stdout bytes.Buffer
	companion, err := NewCompanion(runner, cfg, cache, &stdout, nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := companion.Install(context.Background(), "server", true); err != nil {
		t.Fatal(err)
	}
	if !runner.hasRunPrefix("scp\x00") {
		t.Fatalf("missing scp: %v", runner.runs)
	}
	if !containsCall(runner.calls, "mkdir -p") || !containsCall(runner.calls, wrapperMarker) {
		t.Fatalf("missing install scripts: %v", runner.calls)
	}
	if !strings.Contains(stdout.String(), "installed zmx 1.0.2") {
		t.Fatalf("stdout = %q", stdout.String())
	}
}

func TestInstallRefusesVersionChangingUpgradeWithLiveSessions(t *testing.T) {
	runner := &fakeRunner{outputs: map[string]string{
		remoteShellKey("server", ownershipScript()):                     "managed\n",
		remoteShellKey("server", `"$HOME/.local/bin/zmx" version`):      "zmx\t\t0.7.1\n",
		remoteShellKey("server", `"$HOME/.local/bin/zmx" list --short`): "old.live\n",
	}}
	cfg := testConfig()
	cfg.ZMXVersion = "1.0.2"
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(runner, cfg, cache, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	err = companion.Install(context.Background(), "server", true)
	if err == nil || !strings.Contains(err.Error(), "live zmx sessions") || !strings.Contains(err.Error(), "old.live") {
		t.Fatalf("error = %v", err)
	}
	if runner.hasRunPrefix("scp\x00") {
		t.Fatalf("live sessions allowed binary replacement: %v", runner.runs)
	}
}

func TestInstallRefusesUnmanagedZMXWithoutForce(t *testing.T) {
	runner := &fakeRunner{outputs: map[string]string{
		remoteShellKey("server", ownershipScript()): "unmanaged\n",
	}}
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(runner, testConfig(), cache, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = companion.Install(context.Background(), "server", false)
	if err == nil || !strings.Contains(err.Error(), "unmanaged") {
		t.Fatalf("error = %v", err)
	}
	if runner.hasRunPrefix("scp\x00") {
		t.Fatalf("unmanaged zmx was replaced: %v", runner.runs)
	}
}

func TestSessionCommandsAreLocalOrRemote(t *testing.T) {
	runner := &fakeRunner{}
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(runner, testConfig(), cache, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := companion.List(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if err := companion.Kill(context.Background(), "main", "server"); err != nil {
		t.Fatal(err)
	}
	if !runner.hasRun(commandKey("sh", "-lc", `"$HOME/.local/bin/zmx" list`)) {
		t.Fatalf("missing local list: %v", runner.runs)
	}
	if !runner.hasRun(remoteShellKey("server", `"$HOME/.local/bin/zmx" kill 'main'`)) {
		t.Fatalf("missing remote kill: %v", runner.runs)
	}
}

func TestAttachInsidePrefixedSessionClearsPrefixForSwitch(t *testing.T) {
	t.Setenv("ZMX_SESSION", "p.z.user.1")
	t.Setenv("ZMX_SESSION_PREFIX", "p.")
	runner := &fakeRunner{}
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(runner, testConfig(), cache, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := companion.Attach(t.Context(), SessionTarget{Session: "z.root.1"}, nil); err != nil {
		t.Fatal(err)
	}
	want := commandKey("env", "ZMX_SESSION_PREFIX=", filepath.Join(companion.home, ".local", "bin", "zmx"), "attach", "z.root.1")
	if !runner.hasRun(want) {
		t.Fatalf("switch command = %v, want %q", runner.runs, want)
	}
}

func TestAttachKeepsPrefixOnInitialClient(t *testing.T) {
	t.Setenv("ZMX_SESSION", "")
	t.Setenv("ZMX_SESSION_PREFIX", "p.")
	runner := &fakeRunner{}
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(runner, testConfig(), cache, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := companion.Attach(t.Context(), SessionTarget{Session: "z.user.2"}, nil); err != nil {
		t.Fatal(err)
	}
	want := commandKey(filepath.Join(companion.home, ".local", "bin", "zmx"), "attach", "z.user.2")
	if !runner.hasRun(want) {
		t.Fatalf("initial attach = %v, want %q", runner.runs, want)
	}
}

func TestRemoteAttachUsesTargetPrefixNotLocalPrefix(t *testing.T) {
	t.Setenv("ZMX_SESSION", "local.z.user.1")
	t.Setenv("ZMX_SESSION_PREFIX", "local.")
	runner := &fakeRunner{}
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(runner, testConfig(), cache, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := companion.Attach(t.Context(), SessionTarget{Host: "server", Session: "z.root.1"}, nil); err != nil {
		t.Fatal(err)
	}
	if len(runner.runs) != 1 {
		t.Fatalf("runs = %v", runner.runs)
	}
	script := runner.runs[0]
	for _, want := range []string{
		`if test -n "${ZMX_SESSION:-}" && test -n "${ZMX_SESSION_PREFIX:-}"; then export ZMX_SESSION_PREFIX=; fi`,
		`z.root.1`,
		`exec "$HOME/.local/bin/zmx" attach "$gx_attach_session"`,
	} {
		if !strings.Contains(script, want) {
			t.Fatalf("remote attach missing %q: %s", want, script)
		}
	}
	if strings.Contains(script, "local.") {
		t.Fatalf("remote attach baked local prefix: %s", script)
	}
}

func TestInstallRollsBackWhenPublishedBinaryFails(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	binDir := filepath.Join(home, ".local", "bin")
	stateDir := filepath.Join(home, ".local", "state", "gx")
	if err := os.MkdirAll(binDir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0750); err != nil {
		t.Fatal(err)
	}
	oldBinary := []byte("old binary")
	oldWrapper := []byte(zmxWrapper())
	if err := os.WriteFile(filepath.Join(binDir, "zmx.bin"), oldBinary, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "zmx"), oldWrapper, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "managed-zmx"), []byte("old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	newBinary := []byte("#!/bin/sh\ncase \"$0\" in *.tmp) printf 'zmx\\t\\t1.0.2\\n' ;; *) exit 1 ;; esac\n")
	archive := testZMXArchive(t, newBinary)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(archive) }))
	defer server.Close()
	cfg := DefaultConfig()
	cfg.Assets[Platform{OS: "linux", Arch: "x86_64"}] = testPinnedAsset(server.URL, archive, newBinary)
	cache, _ := NewAssetCache(t.TempDir(), server.Client(), false)
	runner := OSRunner{Stdout: io.Discard, Stderr: io.Discard}
	companion, err := NewCompanion(runner, cfg, cache, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	if err := companion.Install(context.Background(), "", true); err == nil {
		t.Fatal("expected published binary verification failure")
	}
	for path, want := range map[string][]byte{
		filepath.Join(binDir, "zmx.bin"):       oldBinary,
		filepath.Join(binDir, "zmx"):           oldWrapper,
		filepath.Join(stateDir, "managed-zmx"): []byte("old\n"),
	} {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("rollback %s = %q, %v; want %q", path, got, err, want)
		}
	}
}

func TestUninstallRefusesReplacedManagedBinary(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	binDir := filepath.Join(home, ".local", "bin")
	stateDir := filepath.Join(home, ".local", "state", "gx")
	if err := os.MkdirAll(binDir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "zmx"), []byte(zmxWrapper()), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "zmx.bin"), []byte("user replacement"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stateDir, "managed-zmx"), []byte("0.7.0 "+strings.Repeat("0", 64)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(OSRunner{Stdout: io.Discard, Stderr: io.Discard}, DefaultConfig(), cache, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := companion.Uninstall(context.Background(), ""); err == nil {
		t.Fatal("expected uninstall to refuse replaced binary")
	}
	if _, err := os.Stat(filepath.Join(binDir, "zmx.bin")); err != nil {
		t.Fatalf("replacement was removed: %v", err)
	}
}

func TestUninstallPreservesBrokenUserSymlink(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	binDir := filepath.Join(home, ".local", "bin")
	if err := os.MkdirAll(binDir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/missing/user-zmx", filepath.Join(binDir, "zmx")); err != nil {
		t.Fatal(err)
	}
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(OSRunner{Stdout: io.Discard, Stderr: io.Discard}, DefaultConfig(), cache, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := companion.Uninstall(context.Background(), ""); err == nil {
		t.Fatal("expected uninstall to preserve broken user symlink")
	}
	if info, err := os.Lstat(filepath.Join(binDir, "zmx")); err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("user symlink was changed: %v, %v", info, err)
	}
}

func TestOwnershipEmptyForOrphanStateAndBrokenWrapper(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	binDir := filepath.Join(home, ".local", "bin")
	stateDir := filepath.Join(home, ".local", "state", "gx")
	if err := os.MkdirAll(binDir, 0750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0750); err != nil {
		t.Fatal(err)
	}
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(OSRunner{Stdout: io.Discard, Stderr: io.Discard}, DefaultConfig(), cache, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(stateDir, "managed-zmx"), []byte("0.7.0 "+strings.Repeat("a", 64)+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ownership, err := companion.ownership(context.Background(), companion.installer(""))
	if err != nil || ownership != "empty" {
		t.Fatalf("orphan state ownership=%q err=%v", ownership, err)
	}
	if err := companion.Uninstall(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(stateDir, "managed-zmx")); !os.IsNotExist(err) {
		t.Fatalf("orphan state not removed: %v", err)
	}

	if err := os.WriteFile(filepath.Join(binDir, "zmx"), []byte(zmxWrapper()), 0755); err != nil {
		t.Fatal(err)
	}
	ownership, err = companion.ownership(context.Background(), companion.installer(""))
	if err != nil || ownership != "empty" {
		t.Fatalf("wrapper-only ownership=%q err=%v", ownership, err)
	}
}

func TestConfigureRequiresBinary(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(OSRunner{Stdout: io.Discard, Stderr: io.Discard}, DefaultConfig(), cache, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	err = companion.Configure(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "configure zmx wrapper") {
		t.Fatalf("error = %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "bin", "zmx")); !os.IsNotExist(err) {
		t.Fatalf("configure wrote wrapper without binary: %v", err)
	}
}

func TestConfigureMigratesManagedV2Wrapper(t *testing.T) {
	testConfigureMigratesLegacyWrapper(t, legacyWrapperV2())
}

func TestConfigureMigratesManagedV3Wrapper(t *testing.T) {
	testConfigureMigratesLegacyWrapper(t, legacyWrapperV3())
}

func testConfigureMigratesLegacyWrapper(t *testing.T, legacyWrapper string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	binDir := filepath.Join(home, ".local", "bin")
	stateDir := filepath.Join(home, ".local", "state", "gx")
	if err := os.MkdirAll(binDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0o750); err != nil {
		t.Fatal(err)
	}
	binary := []byte("#!/bin/sh\nexit 0\n")
	if err := os.WriteFile(filepath.Join(binDir, "zmx.bin"), binary, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "zmx"), []byte(legacyWrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	state := "0.7.0 " + testSHA256(binary) + "\n"
	if err := os.WriteFile(filepath.Join(stateDir, "managed-zmx"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(OSRunner{Stdout: io.Discard, Stderr: io.Discard}, DefaultConfig(), cache, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	if err := companion.Configure(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	wrapper, err := os.ReadFile(filepath.Join(binDir, "zmx"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wrapper), wrapperMarker) || strings.Contains(string(wrapper), legacyWrapperMarkerV2) {
		t.Fatalf("configured wrapper = %q", wrapper)
	}
	ownership, err := companion.ownership(context.Background(), companion.installer(""))
	if err != nil || ownership != "managed" {
		t.Fatalf("ownership=%q err=%v", ownership, err)
	}
}

func TestConfigureRefusesForeignWrapper(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	binDir := filepath.Join(home, ".local", "bin")
	stateDir := filepath.Join(home, ".local", "state", "gx")
	if err := os.MkdirAll(binDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0o750); err != nil {
		t.Fatal(err)
	}
	binary := []byte("#!/bin/sh\nexit 0\n")
	foreign := []byte("#!/bin/sh\nprintf 'foreign\\n'\n")
	if err := os.WriteFile(filepath.Join(binDir, "zmx.bin"), binary, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "zmx"), foreign, 0o755); err != nil {
		t.Fatal(err)
	}
	state := "0.7.0 " + testSHA256(binary) + "\n"
	if err := os.WriteFile(filepath.Join(stateDir, "managed-zmx"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	companion, err := NewCompanion(OSRunner{Stdout: io.Discard, Stderr: io.Discard}, DefaultConfig(), cache, io.Discard, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	err = companion.Configure(context.Background(), "")
	if err == nil || !strings.Contains(err.Error(), "configure zmx wrapper") {
		t.Fatalf("error = %v", err)
	}
	wrapper, readErr := os.ReadFile(filepath.Join(binDir, "zmx"))
	if readErr != nil || !bytes.Equal(wrapper, foreign) {
		t.Fatalf("foreign wrapper changed: %q, %v", wrapper, readErr)
	}
}

func TestDoctorReportsManagedOwnership(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	binDir := filepath.Join(home, ".local", "bin")
	stateDir := filepath.Join(home, ".local", "state", "gx")
	if err := os.MkdirAll(binDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(stateDir, 0o750); err != nil {
		t.Fatal(err)
	}
	binary := []byte("#!/bin/sh\nprintf 'zmx\\t\\t0.7.0\\n'\n")
	if err := os.WriteFile(filepath.Join(binDir, "zmx.bin"), binary, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "zmx"), []byte(zmxWrapper()), 0o755); err != nil {
		t.Fatal(err)
	}
	state := "0.7.0 " + testSHA256(binary) + "\n"
	if err := os.WriteFile(filepath.Join(stateDir, "managed-zmx"), []byte(state), 0o600); err != nil {
		t.Fatal(err)
	}
	cache, _ := NewAssetCache(t.TempDir(), nil, true)
	var stdout bytes.Buffer
	companion, err := NewCompanion(OSRunner{Stdout: io.Discard, Stderr: io.Discard}, DefaultConfig(), cache, &stdout, io.Discard)
	if err != nil {
		t.Fatal(err)
	}

	if err := companion.Doctor(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "managed zmx: managed\n") {
		t.Fatalf("doctor output = %q", stdout.String())
	}
}

func containsCall(calls []string, fragment string) bool {
	for _, call := range calls {
		if strings.Contains(call, fragment) {
			return true
		}
	}
	return false
}

func TestPublicationFailuresPreserveOriginals(t *testing.T) {
	for _, failure := range []string{"mkdir", "backup-bin", "backup-wrapper", "publish-wrapper", "publish-state", "restore"} {
		t.Run(failure, func(t *testing.T) {
			home := t.TempDir()
			bin := filepath.Join(home, ".local/bin")
			state := filepath.Join(home, ".local/state/gx/managed-zmx")
			os.MkdirAll(bin, 0750)
			os.MkdirAll(filepath.Dir(state), 0750)
			originals := map[string]string{filepath.Join(bin, "zmx.bin"): "binary", filepath.Join(bin, "zmx"): "wrapper", state: "state"}
			for path, content := range originals {
				if err := os.WriteFile(path, []byte(content), 0755); err != nil {
					t.Fatal(err)
				}
			}
			os.WriteFile(filepath.Join(bin, ".zmx-test.tmp"), []byte("#!/bin/sh\nexit 1\n"), 0755)
			prefix := `gx_failure=` + shellQuote(failure) + `; mv() {
case "$gx_failure:$2:$3" in
backup-bin:*zmx.bin:*.bak|backup-wrapper:*bin/zmx:*.bak|publish-wrapper:*.tmp:*bin/zmx|publish-state:*.tmp:*managed-zmx|restore:*.bak:*bin/zmx) return 1 ;;
esac
command mv "$@"
}
mkdir() { if test "$gx_failure" = mkdir; then return 1; fi; command mkdir "$@"; }
`
			cmd := exec.Command("sh", "-c", prefix+publishScript(".zmx-test.tmp", "1.0.2", "digest"))
			cmd.Env = append(os.Environ(), "HOME="+home)
			out, err := cmd.CombinedOutput()
			if err == nil {
				t.Fatal("expected failure")
			}
			for path, want := range originals {
				if failure == "restore" && path == filepath.Join(bin, "zmx") {
					backup := path + ".gx-test.bak"
					got, err := os.ReadFile(backup)
					if err != nil || string(got) != want || !strings.Contains(string(out), backup) {
						t.Fatalf("backup lost: %q %v %s", got, err, out)
					}
					continue
				}
				got, err := os.ReadFile(path)
				if err != nil || string(got) != want {
					t.Errorf("%s: %q %v; output %s", path, got, err, out)
				}
			}
		})
	}
}

func TestLifecycleLockExcludesOtherOperations(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	installer := newLocalInstaller(OSRunner{})
	release, err := acquireLifecycleLock(t.Context(), installer)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	c, _ := NewCompanion(OSRunner{}, DefaultConfig(), nil, nil, nil)
	for _, op := range []func() error{
		func() error { return c.Install(t.Context(), "", false) },
		func() error { return c.Configure(t.Context(), "") },
		func() error { return c.Uninstall(t.Context(), "") },
	} {
		if err := op(); err == nil {
			t.Fatal("operation bypassed lifecycle lock")
		}
	}
}

func TestOwnershipRejectsModifiedWrapperWithMarker(t *testing.T) {
	for _, old := range []string{legacyWrapperV2(), legacyWrapperV3(), zmxWrapper()} {
		home := t.TempDir()
		t.Setenv("HOME", home)
		wrapper := writeTestWrapper(t, filepath.Join(home, ".local/bin"))
		binary, _ := os.ReadFile(wrapper + ".bin")
		state := filepath.Join(home, ".local/state/gx/managed-zmx")
		os.MkdirAll(filepath.Dir(state), 0750)
		os.WriteFile(state, []byte("1.0.2 "+testSHA256(binary)+"\n"), 0600)
		os.WriteFile(wrapper, []byte(old+"# user change\n"), 0755)
		c, _ := NewCompanion(OSRunner{}, DefaultConfig(), nil, nil, nil)
		if err := c.Configure(t.Context(), ""); err == nil {
			t.Fatal("modified wrapper configured")
		}
		if err := c.Uninstall(t.Context(), ""); err == nil {
			t.Fatal("modified wrapper uninstalled")
		}
		got, _ := os.ReadFile(wrapper)
		if string(got) != old+"# user change\n" {
			t.Fatal("user wrapper changed")
		}
	}
}
