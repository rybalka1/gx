package gx

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvHooksPreserveStatusAndDisableFailedSession(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			if _, err := exec.LookPath(shell); err != nil {
				t.Skip(shell + " unavailable")
			}
			if os.Getuid() == 0 {
				t.Skip("hooks deliberately disabled for root")
			}
			home := t.TempDir()
			os.MkdirAll(filepath.Join(home, ".local/bin"), 0755)
			fake := `#!/bin/sh
printf x >> "$HOME/calls"
test -z "$ZMX_SESSION_PREFIX" || exit 9
case "$*" in *full.session*) ;; *) exit 8 ;; esac
if test -f "$HOME/fail"; then echo Timeout >&2; exit 1; fi
case "$*" in
 *-s*) printf '%s\n' "export GX_TRACKED='a quoted value';" 'unset GX_REMOVED;' ;;
 *) printf '%s\n' 'GX_TRACKED=a quoted value' '-GX_REMOVED' ;;
esac
`
			os.WriteFile(filepath.Join(home, ".local/bin/zmx"), []byte(fake), 0755)
			hook, _ := envHook(shell)
			path := filepath.Join(home, "hook")
			os.WriteFile(path, []byte(hook), 0600)
			script := `. "$HOME/hook"; . "$HOME/hook"; export ZMX_SESSION=full.session ZMX_SESSION_PREFIX=wrong GX_REMOVED=old; false; _gx_env_prompt; gx_result=$?; test "$gx_result" = 1 && test "$GX_TRACKED" = 'a quoted value' && test -z "${GX_REMOVED+x}" || exit 11; touch "$HOME/fail"; _gx_env_prompt; _gx_env_prompt; test "$(cat "$HOME/calls")" = xx || exit 12; ZMX_SESSION=other.full.session; _gx_env_prompt; test "$(cat "$HOME/calls")" = xxx || exit 13; . "$HOME/hook"; _gx_env_prompt; test "$(cat "$HOME/calls")" = xxxx || exit 14`
			if shell == "fish" {
				script = `source "$HOME/hook"; source "$HOME/hook"; set -gx ZMX_SESSION full.session; set -gx ZMX_SESSION_PREFIX wrong; set -gx GX_REMOVED old; false; _gx_env_prompt; set gx_result $status; test $gx_result = 1; and test "$GX_TRACKED" = 'a quoted value'; and not set -q GX_REMOVED; or exit 11; touch "$HOME/fail"; _gx_env_prompt; _gx_env_prompt; test (cat "$HOME/calls") = xx; or exit 12; set -gx ZMX_SESSION other.full.session; _gx_env_prompt; test (cat "$HOME/calls") = xxx; or exit 13; source "$HOME/hook"; _gx_env_prompt; test (cat "$HOME/calls") = xxxx; or exit 14`
			}
			cmd := exec.Command(shell, "-ic", script)
			cmd.Env = append(os.Environ(), "HOME="+home, "ZDOTDIR="+home, "XDG_CONFIG_HOME="+home)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%s: %v\n%s", shell, err, out)
			}
		})
	}
}

func TestConfigureHookLifecycleAndDryRun(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root rc files are intentionally protected")
	}
	for _, shell := range []string{"bash", "zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			t.Setenv("ZDOTDIR", filepath.Join(home, "zdot"))
			t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "xdg"))
			wrapper := writeTestWrapper(t, filepath.Join(home, ".local/bin"))
			binary, _ := os.ReadFile(wrapper + ".bin")
			state := filepath.Join(home, ".local/state/gx/managed-zmx")
			os.MkdirAll(filepath.Dir(state), 0750)
			os.WriteFile(state, []byte("0.8.1 "+testSHA256(binary)+"\n"), 0600)
			path := filepath.Join(home, ".bashrc")
			if shell == "zsh" {
				path = filepath.Join(home, "zdot/.zshrc")
			}
			if shell == "fish" {
				path = filepath.Join(home, "xdg/fish/conf.d/gx-env.fish")
			}
			os.MkdirAll(filepath.Dir(path), 0750)
			before := []byte("# user configuration\n")
			os.WriteFile(path, before, 0600)
			var output bytes.Buffer
			c, _ := NewCompanion(OSRunner{}, DefaultConfig(), nil, &output, nil)
			options := configureOptions{Shell: shell, EnvHook: true, DryRun: true}
			if err := c.configureWithOptions(t.Context(), "", options); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(path)
			if !bytes.Equal(got, before) || !strings.Contains(output.String(), hookBegin) {
				t.Fatal("dry-run mutated or failed to show hook")
			}
			options.DryRun = false
			if err := c.configureWithOptions(t.Context(), "", options); err != nil {
				t.Fatal(err)
			}
			first, _ := os.ReadFile(path)
			if err := c.configureWithOptions(t.Context(), "", options); err != nil {
				t.Fatal(err)
			}
			second, _ := os.ReadFile(path)
			if !bytes.Equal(first, second) {
				t.Fatal("non-idempotent hook")
			}
			backups, _ := filepath.Glob(path + ".gx-backup-*")
			if len(backups) != 1 {
				t.Fatalf("backups: %v", backups)
			}
			options.EnvHook = false
			options.RemoveEnvHook = true
			if err := c.configureWithOptions(t.Context(), "", options); err != nil {
				t.Fatal(err)
			}
			got, _ = os.ReadFile(path)
			if !bytes.Equal(got, before) {
				t.Fatalf("user configuration changed: %q", got)
			}
			os.WriteFile(path, append(first, []byte("# extra\n")...), 0600)
			modified := bytes.Replace(first, []byte("_gx_env_prompt"), []byte("_user_prompt"), 1)
			os.WriteFile(path, modified, 0600)
			if err := c.configureWithOptions(t.Context(), "", options); err == nil {
				t.Fatal("modified hook removed")
			}
			got, _ = os.ReadFile(path)
			if !bytes.Equal(got, modified) {
				t.Fatal("modified hook overwritten")
			}
		})
	}
}

func TestBashHookPreservesExistingPromptCommands(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root hooks disabled")
	}
	hook, _ := envHook("bash")
	path := filepath.Join(t.TempDir(), "hook")
	os.WriteFile(path, []byte(hook), 0600)
	for _, init := range []string{`PROMPT_COMMAND='old_prompt'`, `PROMPT_COMMAND=(old_prompt)`} {
		script := `old_prompt() { test "$?" = 7 || exit 31; printf old; }; ` + init + `; source ` + shellQuote(path) + `; source ` + shellQuote(path) + `; IFS=";"; (exit 7); eval "${PROMPT_COMMAND[*]}"`
		cmd := exec.Command("bash", "--norc", "-ic", script)
		cmd.Env = append(os.Environ(), "ZMX_SESSION=")
		out, err := cmd.CombinedOutput()
		if err != nil || strings.Count(string(out), "old") != 1 {
			t.Fatalf("%v: %s", err, out)
		}
	}
}

func TestOtherShellHooksPreserveExistingCallbacks(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root hooks disabled")
	}
	for _, shell := range []string{"zsh", "fish"} {
		t.Run(shell, func(t *testing.T) {
			if _, err := exec.LookPath(shell); err != nil {
				t.Skip(shell + " unavailable")
			}
			hook, _ := envHook(shell)
			path := filepath.Join(t.TempDir(), "hook")
			if err := os.WriteFile(path, []byte(hook), 0600); err != nil {
				t.Fatal(err)
			}
			script := `old_prompt() { test "$?" = 7 || exit 31; printf old; }; precmd_functions=(old_prompt); source ` + shellQuote(path) + `; source ` + shellQuote(path) + `; test "${#precmd_functions}" = 2 || exit 32; (exit 7); eval "${(j:;:)precmd_functions}"`
			if shell == "fish" {
				script = `function old_prompt --on-event fish_prompt; set -g gx_seen (math $gx_seen + 1); end; source ` + shellQuote(path) + `; source ` + shellQuote(path) + `; set -g gx_seen 0; emit fish_prompt; test $gx_seen = 1; or exit 31; printf old`
			}
			cmd := exec.Command(shell, "-ic", script)
			cmd.Env = append(os.Environ(), "ZMX_SESSION=", "ZDOTDIR="+t.TempDir(), "XDG_CONFIG_HOME="+t.TempDir())
			if out, err := cmd.CombinedOutput(); err != nil || strings.Count(string(out), "old") != 1 {
				t.Fatalf("%s: %s %v", shell, out, err)
			}
		})
	}
}
