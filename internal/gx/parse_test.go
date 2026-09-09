package gx

import "testing"

func TestParseZMXVersion(t *testing.T) {
	got, err := parseZMXVersion("zmx\t\t0.6.0\nghostty_vt\tghostty\n")
	if err != nil {
		t.Fatalf("parseZMXVersion returned error: %v", err)
	}
	if got != "0.6.0" {
		t.Fatalf("version = %q, want %q", got, "0.6.0")
	}
}

func TestParseZMXVersionRejectsUnknownOutput(t *testing.T) {
	if _, err := parseZMXVersion("not zmx\n"); err == nil {
		t.Fatal("expected parse error")
	}
}

func TestNormalizePlatform(t *testing.T) {
	if got := normalizeOS("Darwin"); got != "macos" {
		t.Fatalf("normalizeOS = %q, want macos", got)
	}
	if got := normalizeArch("amd64"); got != "x86_64" {
		t.Fatalf("normalizeArch = %q, want x86_64", got)
	}
	if got := normalizeArch("arm64"); got != "aarch64" {
		t.Fatalf("normalizeArch = %q, want aarch64", got)
	}
}

func TestShellQuote(t *testing.T) {
	got := shellQuote("/tmp/a'b")
	want := "'/tmp/a'\"'\"'b'"
	if got != want {
		t.Fatalf("shellQuote = %q, want %q", got, want)
	}
}
