package gx

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDoctorReportsHookIntegrityAndLocks(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ZDOTDIR", filepath.Join(home, "zsh"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
	t.Setenv("ZMX_DIR", filepath.Join(home, "sockets"))
	hook, _ := envHook("bash")
	for path, content := range map[string]string{
		".bashrc":                              "# user hook\n" + hook,
		"zsh/.zshrc":                           hookBegin + "\n# user changes\n" + hookEnd + "\n",
		".local/state/gx/lifecycle.lock/owner": "lifecycle-owner",
		".ssh/config.gx-lock/owner":            "ssh-owner",
	} {
		full := filepath.Join(home, path)
		if err := os.MkdirAll(filepath.Dir(full), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	c, err := NewCompanion(OSRunner{}, DefaultConfig(), nil, &out, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.doctorDetails(t.Context(), "", false); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"socket directory: " + filepath.Join(home, "sockets"), "log directory: " + filepath.Join(home, "sockets/logs"), "present, owner=lifecycle-owner", "present, owner=ssh-owner", ".bashrc): installed (activation depends on shell)", ".zshrc): modified", "gx-env.fish): absent"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing %q in %s", want, out.String())
		}
	}
	data, _ := os.ReadFile(filepath.Join(home, "zsh/.zshrc"))
	if string(data) != hookBegin+"\n# user changes\n"+hookEnd+"\n" {
		t.Fatal("doctor changed rc file")
	}
}

func TestDoctorSessionChecksHaveOneDeadline(t *testing.T) {
	for _, slow := range []string{"list", "print-env"} {
		t.Run(slow, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("ZDOTDIR", home)
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
			t.Setenv("ZMX_SESSION_PREFIX", "wrong.")
			dir := filepath.Join(home, ".local/bin")
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			fake := `#!/bin/sh
printf '%s\n' "$1" >> "$HOME/calls"
if test "$1" = ` + shellQuote(slow) + `; then sleep 20; fi
case "$1" in
 list) printf 'first\nsecond\n' ;;
 print-env) test -z "$ZMX_SESSION_PREFIX" || exit 8; echo KEY=value ;;
esac
`
			for _, name := range []string{"zmx", "zmx.bin"} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(fake), 0755); err != nil {
					t.Fatal(err)
				}
			}
			var out bytes.Buffer
			c, _ := NewCompanion(OSRunner{}, DefaultConfig(), nil, &out, nil)
			start := time.Now()
			if err := c.doctorDetails(t.Context(), "", true); err != nil {
				t.Fatal(err)
			}
			if elapsed := time.Since(start); elapsed > 5*time.Second {
				t.Fatalf("3s session budget exceeded: %s", elapsed)
			}
			if !strings.Contains(out.String(), "daemon version unknown") || !strings.Contains(out.String(), "budget exhausted") {
				t.Fatal(out.String())
			}
			calls, _ := os.ReadFile(filepath.Join(home, "calls"))
			if strings.Count(string(calls), "print-env") > 1 {
				t.Fatalf("new budget per session: %s", calls)
			}
		})
	}
}
