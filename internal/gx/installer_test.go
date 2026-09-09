package gx

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocalInstallerPlatform(t *testing.T) {
	installer := localInstaller{runner: &fakeRunner{}, goos: "darwin", goarch: "arm64"}
	platform, err := installer.Platform(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if platform != (Platform{OS: "macos", Arch: "aarch64"}) {
		t.Fatalf("platform = %#v", platform)
	}
}

func TestLocalInstallerPutPublishesExecutableAtomically(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "source")
	destination := filepath.Join(dir, "bin", "zmx.bin")
	if err := os.WriteFile(source, []byte("zmx"), 0600); err != nil {
		t.Fatal(err)
	}
	installer := localInstaller{runner: &fakeRunner{}}

	if err := installer.Put(context.Background(), source, destination); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "zmx" {
		t.Fatalf("destination = %q", data)
	}
	info, err := os.Stat(destination)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0755 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
}

func TestRemoteInstallerUsesSSHAndSCP(t *testing.T) {
	runner := &fakeRunner{outputs: map[string]string{
		remoteShellKey("server", "uname -s && uname -m"): "Linux\nx86_64\n",
	}}
	installer := remoteInstaller{runner: runner, host: "server"}

	platform, err := installer.Platform(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if platform != (Platform{OS: "linux", Arch: "x86_64"}) {
		t.Fatalf("platform = %#v", platform)
	}
	if err := installer.Run(context.Background(), "mkdir -p ~/.local/bin"); err != nil {
		t.Fatal(err)
	}
	if err := installer.Put(context.Background(), "/cache/zmx", ".local/bin/zmx.bin"); err != nil {
		t.Fatal(err)
	}
	if !runner.hasRun(remoteShellKey("server", "mkdir -p ~/.local/bin")) {
		t.Fatalf("missing remote run: %v", runner.runs)
	}
	foundSCP := false
	foundMV := false
	for _, call := range runner.calls {
		if strings.HasPrefix(call, "scp\x00/cache/zmx\x00server:.local/bin/.gx-put-") {
			foundSCP = true
		}
		if strings.Contains(call, "mv -f") && strings.Contains(call, ".local/bin/zmx.bin") {
			foundMV = true
		}
	}
	if !foundSCP || !foundMV {
		t.Fatalf("expected atomic remote put via temp scp+mv, calls=%v", runner.calls)
	}
}
