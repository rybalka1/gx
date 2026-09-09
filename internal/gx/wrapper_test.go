package gx

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestWrapperDoesNotChmodCustomZMXDir(t *testing.T) {
	home := t.TempDir()
	wrapper := writeTestWrapper(t, filepath.Join(home, ".local", "bin"))
	custom := filepath.Join(home, "custom-zmx")
	if err := os.Mkdir(custom, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(custom, 0o777); err != nil {
		t.Fatal(err)
	}

	if _, err := runTestWrapper(wrapper, map[string]string{
		"HOME":    home,
		"ZMX_DIR": custom,
	}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(custom)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o777 {
		t.Fatalf("custom ZMX_DIR mode = %o, want 777", info.Mode().Perm())
	}
}

func TestWrapperResolvesAdjacentBinaryThroughSymlinks(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "actual")
	wrapper := writeTestWrapper(t, realDir)
	linkDir := filepath.Join(root, "links")
	if err := os.MkdirAll(linkDir, 0o750); err != nil {
		t.Fatal(err)
	}
	absolute := filepath.Join(linkDir, "absolute-zmx")
	if err := os.Symlink(wrapper, absolute); err != nil {
		t.Fatal(err)
	}
	relative := filepath.Join(linkDir, "relative-zmx")
	if err := os.Symlink(filepath.Join("..", "actual", "zmx"), relative); err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{absolute, relative} {
		t.Run(filepath.Base(path), func(t *testing.T) {
			home := filepath.Join(root, "home-"+filepath.Base(path))
			out, err := runTestWrapper(path, map[string]string{"HOME": home})
			if err != nil {
				t.Fatal(err)
			}
			lines := nonEmptyLines(out)
			wantDir := filepath.Join(home, ".local", "state", "zmx", "run")
			wantBinary := filepath.Join(realDir, "zmx.bin")
			if len(lines) != 3 || lines[0] != wantDir || lines[1] != wantBinary || lines[2] != home {
				t.Fatalf("wrapper output = %q, want dir=%q binary=%q home=%q", out, wantDir, wantBinary, home)
			}
		})
	}
}

func TestWrapperPrefersZMXHomeOverRootHOME(t *testing.T) {
	root := t.TempDir()
	wrapper := writeTestWrapper(t, filepath.Join(root, "bin"))
	userHome := filepath.Join(root, "user-home")
	out, err := runTestWrapper(wrapper, map[string]string{
		"HOME":     "/root",
		"ZMX_HOME": userHome,
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := nonEmptyLines(out)
	wantDir := filepath.Join(userHome, ".local", "state", "zmx", "run")
	if len(lines) != 3 || lines[0] != wantDir || lines[2] != userHome {
		t.Fatalf("wrapper output = %q, want ZMX_HOME %q", out, userHome)
	}
}

func TestWrapperResolvesSudoUserHomeWithGetent(t *testing.T) {
	root := t.TempDir()
	wrapper := writeTestWrapper(t, filepath.Join(root, "bin"))
	userHome := filepath.Join(root, "linux-user")
	tools := writeWrapperTools(t, map[string]string{
		"id":     "#!/bin/sh\nprintf '0\\n'\n",
		"getent": "#!/bin/sh\nprintf '%s\\n' 'alice:x:1000:1000::" + userHome + ":/bin/sh'\n",
	})
	out, err := runTestWrapper(wrapper, map[string]string{
		"HOME":      "/root",
		"SUDO_USER": "alice",
		"PATH":      tools + string(os.PathListSeparator) + os.Getenv("PATH"),
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := nonEmptyLines(out)
	if len(lines) != 3 || lines[0] != filepath.Join(userHome, ".local", "state", "zmx", "run") || lines[2] != userHome {
		t.Fatalf("wrapper output = %q, want Linux user home %q", out, userHome)
	}
}

func TestWrapperResolvesSudoUserHomeWithDSCL(t *testing.T) {
	root := t.TempDir()
	wrapper := writeTestWrapper(t, filepath.Join(root, "bin"))
	userHome := filepath.Join(root, "mac-user")
	tools := writeWrapperTools(t, map[string]string{
		"id":     "#!/bin/sh\nprintf '0\\n'\n",
		"getent": "#!/bin/sh\nexit 2\n",
		"dscl":   "#!/bin/sh\nprintf '%s\\n' 'NFSHomeDirectory: " + userHome + "'\n",
	})
	out, err := runTestWrapper(wrapper, map[string]string{
		"HOME":      "/root",
		"SUDO_USER": "alice",
		"PATH":      tools + string(os.PathListSeparator) + os.Getenv("PATH"),
	})
	if err != nil {
		t.Fatal(err)
	}
	lines := nonEmptyLines(out)
	if len(lines) != 3 || lines[0] != filepath.Join(userHome, ".local", "state", "zmx", "run") || lines[2] != userHome {
		t.Fatalf("wrapper output = %q, want macOS user home %q", out, userHome)
	}
}

func TestWrapperRefusesUnresolvedSudoUserHome(t *testing.T) {
	root := t.TempDir()
	wrapper := writeTestWrapper(t, filepath.Join(root, "bin"))
	tools := writeWrapperTools(t, map[string]string{
		"id":     "#!/bin/sh\nprintf '0\\n'\n",
		"getent": "#!/bin/sh\nexit 2\n",
		"dscl":   "#!/bin/sh\nexit 2\n",
	})
	out, err := runTestWrapper(wrapper, map[string]string{
		"HOME":      "/root",
		"SUDO_USER": "nobody",
		"PATH":      tools + string(os.PathListSeparator) + os.Getenv("PATH"),
	})
	if err == nil {
		t.Fatal("wrapper succeeded without a resolvable SUDO_USER home")
	}
	want := "zmx wrapper: cannot resolve home for SUDO_USER=nobody; set ZMX_HOME"
	if !strings.Contains(out, want) {
		t.Fatalf("wrapper output = %q, want %q", out, want)
	}
}

func writeTestWrapper(t *testing.T, binDir string) string {
	t.Helper()
	if err := os.MkdirAll(binDir, 0o750); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(binDir, "zmx.bin")
	content := "#!/bin/sh\nprintf '%s\\n' \"$ZMX_DIR\" \"$0\" \"$ZMX_HOME\"\n"
	if err := os.WriteFile(binary, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	wrapper := filepath.Join(binDir, "zmx")
	if err := os.WriteFile(wrapper, []byte(zmxWrapper()), 0o755); err != nil {
		t.Fatal(err)
	}
	return wrapper
}

func writeWrapperTools(t *testing.T, tools map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range tools {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func runTestWrapper(wrapper string, values map[string]string) (string, error) {
	cmd := exec.Command(wrapper)
	blocked := map[string]bool{
		"HOME": true, "PATH": true, "SUDO_USER": true, "ZMX_DIR": true, "ZMX_HOME": true,
	}
	env := make([]string, 0, len(os.Environ())+len(values))
	for _, item := range os.Environ() {
		key, _, _ := strings.Cut(item, "=")
		if !blocked[key] {
			env = append(env, item)
		}
	}
	if _, ok := values["PATH"]; !ok {
		env = append(env, "PATH="+os.Getenv("PATH"))
	}
	for key, value := range values {
		env = append(env, key+"="+value)
	}
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestWrapperDirectoryMode(t *testing.T) {
	for _, mode := range []string{"0700", "750", "0777", "888", "u+rwx", "07500", "-R"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			wrapper := writeTestWrapper(t, filepath.Join(home, "bin"))
			dir := filepath.Join(home, ".local/state/zmx/run")
			if err := os.MkdirAll(dir, 0750); err != nil {
				t.Fatal(err)
			}
			_, err := runTestWrapper(wrapper, map[string]string{"HOME": home, "ZMX_DIR_MODE": mode})
			valid := mode == "0700" || mode == "750" || mode == "0777"
			if (err == nil) != valid {
				t.Fatalf("mode %s: %v", mode, err)
			}
			info, _ := os.Stat(dir)
			want := os.FileMode(0750)
			if valid {
				n, _ := strconv.ParseUint(mode, 8, 32)
				want = os.FileMode(n)
			}
			if info.Mode().Perm() != want {
				t.Fatalf("mode = %o, want %o", info.Mode().Perm(), want)
			}
		})
	}
}
