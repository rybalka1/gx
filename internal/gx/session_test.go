package gx

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSessionPreflightPreservesMetadataLikeNames(t *testing.T) {
	names := []string{"GX_PREFIX=foreign.", "GX_CURRENT=other", "p.z.user.1"}
	runner := &fakeRunner{outputFunc: func(string) (string, error) {
		return "GX_PREFIX=p.\nGX_CURRENT=p.current\n" + strings.Join(names, "\n") + "\n", nil
	}}
	c, err := NewCompanion(runner, DefaultConfig(), nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := c.sessionPreflight(t.Context(), "server")
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.Prefix != "p." || snapshot.Current != "p.current" || !slices.Equal(snapshot.Names, names) {
		t.Fatalf("preflight changed metadata or session names: %+v", snapshot)
	}
}

func TestResolveSessionRejectsSSHOptionAsHost(t *testing.T) {
	if _, err := ResolveSession("-oProxyCommand=sh"); err == nil {
		t.Fatal("expected host validation error")
	}
}

func TestResolveSessionRejectsSCPStyleHost(t *testing.T) {
	if _, err := ResolveSession("server:.local/bin"); err == nil {
		t.Fatal("expected colon validation error")
	}
}

func TestResolveSessionRejectsControlCharacterHost(t *testing.T) {
	if _, err := ResolveSession("server\x00evil"); err == nil {
		t.Fatal("expected control-character validation error")
	}
}

func TestResolveSessionExplicit(t *testing.T) {
	got, err := ResolveSession("km-1", "main")
	if err != nil {
		t.Fatalf("ResolveSession returned error: %v", err)
	}
	want := SessionTarget{Host: "km-1", Session: "main"}
	if got != want {
		t.Fatalf("target = %#v, want %#v", got, want)
	}
}

func TestResolveSessionLeavesMissingNameForAutomaticSelection(t *testing.T) {
	got, err := ResolveSession("km-1")
	if err != nil {
		t.Fatalf("ResolveSession returned error: %v", err)
	}
	want := SessionTarget{Host: "km-1"}
	if got != want {
		t.Fatalf("target = %#v, want %#v", got, want)
	}
}

func TestResolveSessionDoesNotTreatFQDNAsSession(t *testing.T) {
	got, err := ResolveSession("dev.eu.runner")
	if err != nil {
		t.Fatalf("ResolveSession returned error: %v", err)
	}
	want := SessionTarget{Host: "dev.eu.runner"}
	if got != want {
		t.Fatalf("target = %#v, want %#v", got, want)
	}
}

func TestNextNumberedSessionUsesFirstExactGap(t *testing.T) {
	names := []string{"z.user.1", "z.user.3", "z.user.01", "z.user.0", "z.user.x", "z.root.2", "other"}
	if got := nextNumberedSession(names, userSessionPrefix); got != "z.user.2" {
		t.Fatalf("next user session = %q", got)
	}
	if got := nextNumberedSession(names, rootSessionPrefix); got != "z.root.1" {
		t.Fatalf("next root session = %q", got)
	}
}

func TestResolveSessionRejectsEmptySession(t *testing.T) {
	if _, err := ResolveSession("km-1", " "); err == nil {
		t.Fatal("expected error")
	}
}

func TestSessionSelectionUsesTargetPrefix(t *testing.T) {
	t.Setenv("ZMX_SESSION_PREFIX", "local.")
	for _, command := range []string{"attach", "root"} {
		runner := &fakeRunner{outputFunc: func(key string) (string, error) {
			return "GX_PREFIX=remote.\nGX_CURRENT=remote.current\nremote.z.user.1\nremote.z.root.1\n", nil
		}}
		app, _, _ := testApp(t, runner)
		if err := app.Run(t.Context(), []string{command, "--host", "server"}); err != nil {
			t.Fatal(err)
		}
		last := runner.calls[len(runner.calls)-1]
		want := "z.user.2"
		if command == "root" {
			want = "z.root.2"
		}
		if !strings.Contains(last, want) || strings.Contains(last, "remote."+want) || strings.Contains(last, "local.") {
			t.Fatalf("wrong logical name: %s", last)
		}
	}
}

func TestSwitchPreparesCommandAndStopsOnLabelFailure(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("ZMX_SESSION", "current")
	t.Setenv("ZMX_SESSION_PREFIX", "p.")
	bin := filepath.Join(home, ".local/bin")
	os.MkdirAll(bin, 0755)
	fake := `#!/bin/sh
printf '%s\n' "$*" >> "$HOME/calls"
case "$1" in
 list) exit 0 ;;
 run) shift; shift; shift; test "$1" = exec || exit 8; shift; "$@" ;;
 set) exit 42 ;;
 attach) touch "$HOME/switched" ;;
esac
`
	os.WriteFile(filepath.Join(bin, "zmx"), []byte(fake), 0755)
	c, _ := NewCompanion(OSRunner{}, DefaultConfig(), nil, nil, nil)
	err := c.attach(t.Context(), SessionTarget{Session: "target", Labels: "env=dev"}, []string{"sh", "-c", `printf '%s' "$1" > "$HOME/command-result"`, "sh", "quoted ' argument"}, false)
	if exitCode(err) != 42 {
		t.Fatalf("label failure lost: %v", err)
	}
	result, _ := os.ReadFile(filepath.Join(home, "command-result"))
	if string(result) != "quoted ' argument" {
		t.Fatalf("argv lost: %q", result)
	}
	if _, err := os.Stat(filepath.Join(home, "switched")); !os.IsNotExist(err) {
		t.Fatal("switched despite label failure")
	}
}
