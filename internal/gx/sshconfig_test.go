package gx

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestParseSSHConfigRoundTripUnmanaged(t *testing.T) {
	input := strings.Join([]string{
		"# user preamble",
		"Include ~/.ssh/extra",
		"Host other",
		"    HostName 203.0.113.1",
		"Match host *.example",
		"    User matchuser",
		"",
	}, "\n")

	file, err := ParseSSHConfig([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if file.HadManagedBlock {
		t.Fatal("expected no managed block")
	}
	if len(file.Hosts) != 0 {
		t.Fatalf("hosts=%v", file.Hosts)
	}

	// Without managed block, Render always adds empty managed markers.
	out := string(file.Render())
	if !strings.Contains(out, sshManagedBegin) || !strings.Contains(out, sshManagedEnd) {
		t.Fatalf("expected managed markers in render:\n%s", out)
	}
	if !strings.Contains(out, "Include ~/.ssh/extra") {
		t.Fatalf("lost unmanaged content:\n%s", out)
	}
}

func TestParseManagedHostsAndRoundTrip(t *testing.T) {
	input := strings.Join([]string{
		"Host before",
		"    HostName 198.51.100.1",
		sshManagedBegin,
		"Host server",
		"    HostName 192.0.2.10",
		"    User user",
		"    Port 22",
		"    # keep comment",
		"    Compression yes",
		"Host laptop",
		"    HostName 192.0.2.20",
		"    IdentityFile ~/.ssh/id_ed25519",
		"    ProxyJump bastion",
		sshManagedEnd,
		"Host after",
		"    User afteruser",
		"",
	}, "\n")

	file, err := ParseSSHConfig([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if !file.HadManagedBlock {
		t.Fatal("expected managed block")
	}
	if len(file.Hosts) != 2 {
		t.Fatalf("hosts=%d", len(file.Hosts))
	}
	if file.Hosts[0].Name != "server" || file.Hosts[0].HostName != "192.0.2.10" || file.Hosts[0].User != "user" {
		t.Fatalf("host0=%+v", file.Hosts[0])
	}
	if len(file.Hosts[0].Extra) == 0 {
		t.Fatal("expected Extra lines preserved")
	}
	out := string(file.Render())
	reparsed, err := ParseSSHConfig([]byte(out))
	if err != nil {
		t.Fatal(err)
	}
	if len(reparsed.Hosts) != 2 {
		t.Fatalf("reparsed hosts=%d\n%s", len(reparsed.Hosts), out)
	}
	if reparsed.Hosts[0].HostName != "192.0.2.10" || reparsed.Hosts[1].ProxyJump != "bastion" {
		t.Fatalf("reparsed=%+v", reparsed.Hosts)
	}
	if !strings.Contains(out, "Host before") || !strings.Contains(out, "Host after") {
		t.Fatalf("lost prefix/suffix:\n%s", out)
	}
}

func TestParseRejectsPatternInManaged(t *testing.T) {
	input := strings.Join([]string{
		sshManagedBegin,
		"Host d.*",
		"    HostName 192.0.2.10",
		sshManagedEnd,
		"",
	}, "\n")
	if _, err := ParseSSHConfig([]byte(input)); err == nil {
		t.Fatal("expected error for pattern Host")
	}
}

func TestEmptyManagedBlockPreserved(t *testing.T) {
	input := strings.Join([]string{
		"# preamble",
		sshManagedBegin,
		sshManagedEnd,
		"",
	}, "\n")
	file, err := ParseSSHConfig([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	if !file.HadManagedBlock || len(file.Hosts) != 0 {
		t.Fatalf("file=%+v", file)
	}
	out := string(file.Render())
	if !strings.Contains(out, sshManagedBegin+"\n# gx context reset\nHost *\n"+sshManagedEnd) {
		t.Fatalf("empty managed block lost:\n%s", out)
	}
}

func TestSSHConfigManagerAddIdempotentAndBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte("Host other\n    HostName 1.2.3.4\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := NewSSHConfigManager(path)
	mgr.Now = func() time.Time { return time.Date(2026, 7, 27, 12, 0, 0, 0, time.UTC) }

	hostname := "192.0.2.10"
	user := "alice"
	changed, backup, err := mgr.Add("server", SSHHostFields{HostName: &hostname, User: &user}, SSHWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected change")
	}
	if backup == "" || !strings.Contains(backup, ".gx-backup-20260727-120000") {
		t.Fatalf("backup=%q", backup)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatal(err)
	}

	changed, backup, err = mgr.Add("server", SSHHostFields{HostName: &hostname, User: &user}, SSHWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if changed || backup != "" {
		t.Fatalf("idempotent add should no-op: changed=%v backup=%q", changed, backup)
	}

	otherHost := "10.0.0.1"
	_, _, err = mgr.Add("server", SSHHostFields{HostName: &otherHost}, SSHWriteOptions{})
	if err == nil || !strings.Contains(err.Error(), "use gx host edit") {
		t.Fatalf("expected edit hint, got %v", err)
	}
}

func TestSSHConfigManagerDryRunNoWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	original := "Host keep\n    HostName 9.9.9.9\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := NewSSHConfigManager(path)
	hostname := "192.0.2.10"
	var diff bytes.Buffer
	changed, backup, err := mgr.Add("server", SSHHostFields{HostName: &hostname}, SSHWriteOptions{DryRun: true, Diff: &diff})
	if err != nil {
		t.Fatal(err)
	}
	if !changed || backup != "" {
		t.Fatalf("changed=%v backup=%q", changed, backup)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != original {
		t.Fatalf("file modified on dry-run:\n%s", got)
	}
	if !strings.Contains(diff.String(), "+Host server") {
		t.Fatalf("diff=%s", diff.String())
	}
}

func TestSSHConfigManagerEditPreservesExtra(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	content := strings.Join([]string{
		sshManagedBegin,
		"Host server",
		"    HostName 192.0.2.10",
		"    Compression yes",
		sshManagedEnd,
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := NewSSHConfigManager(path)
	user := "bob"
	changed, _, err := mgr.Edit("server", SSHHostFields{User: &user}, SSHWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected change")
	}
	entry, err := mgr.Show("server")
	if err != nil {
		t.Fatal(err)
	}
	if entry.User != "bob" || entry.HostName != "192.0.2.10" {
		t.Fatalf("entry=%+v", entry)
	}
	found := false
	for _, line := range entry.Extra {
		if strings.Contains(line, "Compression yes") {
			found = true
		}
	}
	if !found {
		t.Fatalf("extra lost: %+v", entry.Extra)
	}
}

func TestSSHConfigManagerRemoveRequiresYes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	content := strings.Join([]string{
		sshManagedBegin,
		"Host server",
		"    HostName 192.0.2.10",
		sshManagedEnd,
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := NewSSHConfigManager(path)
	if _, _, err := mgr.Remove("server", SSHWriteOptions{}); err == nil {
		t.Fatal("expected --yes requirement")
	}
	changed, _, err := mgr.Remove("server", SSHWriteOptions{Yes: true})
	if err != nil {
		t.Fatal(err)
	}
	if !changed {
		t.Fatal("expected change")
	}
	hosts, err := mgr.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(hosts) != 0 {
		t.Fatalf("hosts=%v", hosts)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), sshManagedBegin) || !strings.Contains(string(data), sshManagedEnd) {
		t.Fatalf("empty managed block should remain:\n%s", data)
	}
}

func TestSSHConfigManagerAdopt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	content := strings.Join([]string{
		"Host server",
		"    HostName 192.0.2.10",
		"    User alice",
		"    ForwardAgent yes",
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := NewSSHConfigManager(path)
	mgr.Now = func() time.Time { return time.Date(2026, 7, 27, 13, 0, 0, 0, time.UTC) }

	hostname := "192.0.2.10"
	_, _, err := mgr.Add("server", SSHHostFields{HostName: &hostname}, SSHWriteOptions{})
	if err == nil || !strings.Contains(err.Error(), "--adopt") {
		t.Fatalf("expected adopt hint, got %v", err)
	}
	_, _, err = mgr.Add("server", SSHHostFields{HostName: &hostname}, SSHWriteOptions{Adopt: true})
	if err == nil || !strings.Contains(err.Error(), "--yes") {
		t.Fatalf("expected --yes, got %v", err)
	}

	changed, backup, err := mgr.Add("server", SSHHostFields{HostName: &hostname}, SSHWriteOptions{Adopt: true, Yes: true})
	if err != nil {
		t.Fatal(err)
	}
	if !changed || backup == "" {
		t.Fatalf("changed=%v backup=%q", changed, backup)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if strings.Count(text, "Host server") != 1 {
		t.Fatalf("expected one Host server:\n%s", text)
	}
	if !strings.Contains(text, sshManagedBegin) {
		t.Fatalf("missing managed block:\n%s", text)
	}
	// Unmanaged copy should be gone from prefix.
	prefix := strings.Split(text, sshManagedBegin)[0]
	if strings.Contains(prefix, "Host server") {
		t.Fatalf("unmanaged host not removed:\n%s", text)
	}
	entry, err := mgr.Show("server")
	if err != nil {
		t.Fatal(err)
	}
	if entry.User != "alice" {
		t.Fatalf("adopted fields lost: %+v", entry)
	}
	found := false
	for _, line := range entry.Extra {
		if strings.Contains(line, "ForwardAgent yes") {
			found = true
		}
	}
	if !found {
		t.Fatalf("extra not adopted: %+v", entry.Extra)
	}
}

func TestSSHConfigManagerCreateMissingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".ssh", "config")
	mgr := NewSSHConfigManager(path)
	hostname := "192.0.2.10"
	changed, backup, err := mgr.Add("server", SSHHostFields{HostName: &hostname}, SSHWriteOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !changed || backup != "" {
		t.Fatalf("changed=%v backup=%q", changed, backup)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode=%v", info.Mode().Perm())
	}
}

func TestParseRejectsMultiAliasAndDuplicateHost(t *testing.T) {
	multi := strings.Join([]string{sshManagedBegin, "Host foo bar", "    HostName 1.2.3.4", sshManagedEnd, ""}, "\n")
	if _, err := ParseSSHConfig([]byte(multi)); err == nil {
		t.Fatal("expected multi-alias rejection")
	}
	dup := strings.Join([]string{
		sshManagedBegin,
		"Host server", "    HostName 1.2.3.4",
		"Host server", "    HostName 5.6.7.8",
		sshManagedEnd, "",
	}, "\n")
	if _, err := ParseSSHConfig([]byte(dup)); err == nil {
		t.Fatal("expected duplicate rejection")
	}
}

func TestSplitSSHDirectiveEqualsForms(t *testing.T) {
	for _, line := range []string{"HostName=192.0.2.10", "HostName = 192.0.2.10", "HostName 192.0.2.10"} {
		key, value, ok := splitSSHDirective(line)
		if !ok || !strings.EqualFold(key, "HostName") || value != "192.0.2.10" {
			t.Fatalf("line %q -> key=%q value=%q ok=%v", line, key, value, ok)
		}
	}
}

func TestSSHConfigManagerRejectsRemoteCommandAdopt(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	content := "Host server\n    HostName 192.0.2.10\n    RemoteCommand zmx attach %k\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := NewSSHConfigManager(path)
	hostname := "192.0.2.10"
	_, _, err := mgr.Add("server", SSHHostFields{HostName: &hostname}, SSHWriteOptions{Adopt: true, Yes: true})
	if err == nil || !strings.Contains(err.Error(), "RemoteCommand") {
		t.Fatalf("error = %v", err)
	}
}

func TestSSHConfigManagerEditAdoptRequiresHostName(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte("Host server\n    User alice\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := NewSSHConfigManager(path)
	user := "bob"
	_, _, err := mgr.Edit("server", SSHHostFields{User: &user}, SSHWriteOptions{Adopt: true, Yes: true})
	if err == nil || !strings.Contains(err.Error(), "HostName") {
		t.Fatalf("error = %v", err)
	}
}

func TestSSHConfigManagerEditRejectsEmptyHostName(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	content := strings.Join([]string{sshManagedBegin, "Host server", "    HostName 192.0.2.10", sshManagedEnd, ""}, "\n")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := NewSSHConfigManager(path)
	empty := ""
	_, _, err := mgr.Edit("server", SSHHostFields{HostName: &empty}, SSHWriteOptions{})
	if err == nil || !strings.Contains(err.Error(), "cannot be empty") {
		t.Fatalf("error = %v", err)
	}
}

func TestSSHConfigManagerRejectsDuplicateUnmanaged(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	content := "Host server\n    HostName 1.1.1.1\nHost server\n    HostName 2.2.2.2\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := NewSSHConfigManager(path)
	hostname := "1.1.1.1"
	_, _, err := mgr.Add("server", SSHHostFields{HostName: &hostname}, SSHWriteOptions{Adopt: true, Yes: true})
	if err == nil || !strings.Contains(err.Error(), "multiple times") {
		t.Fatalf("error = %v", err)
	}
}

func TestSSHConfigManagerRejectsControlCharactersInFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config")
	original := "Host keep\n    HostName 9.9.9.9\n"
	if err := os.WriteFile(path, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := NewSSHConfigManager(path)
	ptr := func(s string) *string { return &s }

	tests := []struct {
		name   string
		fields SSHHostFields
		key    string
	}{
		{"HostName newline", SSHHostFields{HostName: ptr("203.0.113.1\n    ProxyCommand id")}, "HostName"},
		{"User newline", SSHHostFields{HostName: ptr("192.0.2.10"), User: ptr("alice\n    ProxyCommand id")}, "User"},
		{"Port newline", SSHHostFields{HostName: ptr("192.0.2.10"), Port: ptr("22\n    ProxyCommand id")}, "Port"},
		{"IdentityFile newline", SSHHostFields{HostName: ptr("192.0.2.10"), IdentityFile: ptr("~/.ssh/id_ed25519\n    ProxyCommand id")}, "IdentityFile"},
		{"ProxyJump newline", SSHHostFields{HostName: ptr("192.0.2.10"), ProxyJump: ptr("bastion\n    ProxyCommand id")}, "ProxyJump"},
		{"HostName NUL", SSHHostFields{HostName: ptr("192.0.2.10\x00evil")}, "HostName"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := mgr.Add("server", tt.fields, SSHWriteOptions{DryRun: true})
			if err == nil || !strings.Contains(err.Error(), "control characters") || !strings.Contains(err.Error(), tt.key) {
				t.Fatalf("add error = %v", err)
			}
			got, readErr := os.ReadFile(path)
			if readErr != nil {
				t.Fatal(readErr)
			}
			if string(got) != original {
				t.Fatalf("ssh config modified on rejected add:\n%s", got)
			}
		})
	}

	good := "192.0.2.10"
	if _, _, err := mgr.Add("server", SSHHostFields{HostName: &good}, SSHWriteOptions{}); err != nil {
		t.Fatal(err)
	}
	user := "alice\n    ProxyCommand id"
	_, _, err := mgr.Edit("server", SSHHostFields{User: &user}, SSHWriteOptions{})
	if err == nil || !strings.Contains(err.Error(), "ssh User cannot contain control characters") {
		t.Fatalf("edit error = %v", err)
	}
	file, err := mgr.Load()
	if err != nil {
		t.Fatal(err)
	}
	if idx := file.findHost("server"); idx < 0 || file.Hosts[idx].User != "" {
		t.Fatalf("edit wrote rejected field: %+v", file.Hosts)
	}
}

func TestSSHConfigEffectiveValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	original := "Host *\n    User default-user\n    Port 22\n"
	os.WriteFile(path, []byte(original), 0600)
	mgr := NewSSHConfigManager(path)
	hostname, user, port, identity := "192.0.2.10", "alice", "2222", `/tmp/a "quoted" key`
	if _, _, err := mgr.Add("server", SSHHostFields{HostName: &hostname, User: &user, Port: &port, IdentityFile: &identity}, SSHWriteOptions{}); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("ssh", "-G", "-F", path, "server").Output()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"user alice\n", "port 2222\n", "identityfile " + identity + "\n"} {
		if !strings.Contains(string(out), want) {
			t.Fatalf("missing %q in %s", want, out)
		}
	}
	data, _ := os.ReadFile(path)
	if !strings.HasSuffix(string(data), original) {
		t.Fatal("unmanaged defaults changed")
	}
	if _, _, err := mgr.Edit("server", SSHHostFields{Port: &port}, SSHWriteOptions{}); err != nil {
		t.Fatal(err)
	}
}

func TestSSHIdentityListSurvivesAdoptAndEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	os.WriteFile(path, []byte("Host server\n HostName 192.0.2.1\n IdentityFile \"/tmp/key one\"\n IdentityFile /tmp/two\n"), 0600)
	mgr := NewSSHConfigManager(path)
	user := "alice"
	if _, _, err := mgr.Edit("server", SSHHostFields{User: &user}, SSHWriteOptions{Adopt: true, Yes: true}); err != nil {
		t.Fatal(err)
	}
	entry, err := mgr.Show("server")
	if err != nil || !slices.Equal(entry.IdentityFiles, []string{"/tmp/key one", "/tmp/two"}) {
		t.Fatalf("%+v %v", entry, err)
	}
	out, err := exec.Command("ssh", "-G", "-F", path, "server").Output()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), "identityfile /tmp/key one\nidentityfile /tmp/two\n") {
		t.Fatalf("keys/order lost: %s", out)
	}
	identity := "/tmp/replacement"
	if _, _, err := mgr.Edit("server", SSHHostFields{IdentityFile: &identity}, SSHWriteOptions{}); err != nil {
		t.Fatal(err)
	}
	entry, _ = mgr.Show("server")
	if !slices.Equal(entry.IdentityFiles, []string{identity}) {
		t.Fatal(entry)
	}
}

func TestSSHConfigParsesEscapedIdentityFileSpace(t *testing.T) {
	file, err := ParseSSHConfig([]byte(sshManagedBegin + "\nHost server\n IdentityFile /tmp/key\\ one\n" + sshManagedEnd + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	if got, want := file.Hosts[0].IdentityFiles, []string{"/tmp/key one"}; !slices.Equal(got, want) {
		t.Fatalf("IdentityFiles = %q, want %q", got, want)
	}
}

func sshEffectiveConfig(t *testing.T, path, host string) string {
	t.Helper()
	out, err := exec.Command("ssh", "-G", "-F", path, host).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestSSHIdentityEscapingSurvivesAdoptEditAndAdd(t *testing.T) {
	for _, value := range []string{
		`/tmp/key\name`, `"/tmp/key\name"`, `'/tmp/key\name'`,
		`/tmp/key\ one`, `"/tmp/key\ one"`, `"/tmp/key\\name"`,
		`/tmp/key#name`, `"/tmp/key#name"`, `"/tmp/a \"quoted\" key"`,
		`/tmp/key\'name`, `/tmp/key\`, `/tmp/key # comment`,
	} {
		t.Run(value, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config")
			original := "Host server\n HostName example.invalid\n IdentityFile " + value + "\n IdentityFile /tmp/second\n"
			if err := os.WriteFile(path, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			identities := func() []string {
				var result []string
				for _, line := range strings.Split(sshEffectiveConfig(t, path, "server"), "\n") {
					if identity, ok := strings.CutPrefix(line, "identityfile "); ok {
						result = append(result, identity)
					}
				}
				return result
			}
			want := identities()
			mgr := NewSSHConfigManager(path)
			user, port := "alice", "2222"
			for _, edit := range []struct {
				fields SSHHostFields
				opts   SSHWriteOptions
			}{
				{SSHHostFields{User: &user}, SSHWriteOptions{Adopt: true, Yes: true}},
				{SSHHostFields{Port: &port}, SSHWriteOptions{}},
			} {
				if _, _, err := mgr.Edit("server", edit.fields, edit.opts); err != nil {
					t.Fatal(err)
				}
				if got := identities(); !slices.Equal(got, want) {
					t.Fatalf("OpenSSH identities changed: got %q, want %q", got, want)
				}
				entry, err := mgr.Show("server")
				if err != nil || !slices.Equal(entry.IdentityFiles, want) {
					t.Fatalf("gx identities: %+v, %v, want %q", entry, err, want)
				}
			}
			path = filepath.Join(t.TempDir(), "config")
			mgr = NewSSHConfigManager(path)
			hostname := "example.invalid"
			if _, _, err := mgr.Add("server", SSHHostFields{HostName: &hostname, IdentityFile: &want[0]}, SSHWriteOptions{}); err != nil {
				t.Fatal(err)
			}
			if got := identities(); !slices.Equal(got, want[:1]) {
				t.Fatalf("new host identities: got %q, want %q", got, want[:1])
			}
		})
	}
}

func TestSSHManagedBlockMovePreservesEffectiveConfig(t *testing.T) {
	for _, reset := range []bool{false, true} {
		t.Run(fmt.Sprint(reset), func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config")
			prefix := "# unmanaged prefix\nHost before\n User alice\nHost *\n ServerAliveInterval 42\n"
			suffix := "# unmanaged suffix\nHost after\n User carol\n"
			trailer := ""
			if reset {
				trailer = "# gx context reset\nHost *\n"
				suffix = " ServerAliveCountMax 7\n" + suffix
			}
			original := prefix + sshManagedBegin + "\nHost server\n HostName example.invalid\n User bob\n" + trailer + sshManagedEnd + "\n" + suffix
			if err := os.WriteFile(path, []byte(original), 0600); err != nil {
				t.Fatal(err)
			}
			before := make(map[string]string)
			for _, host := range []string{"before", "server", "after", "unrelated"} {
				before[host] = sshEffectiveConfig(t, path, host)
			}
			hostname := "another.invalid"
			if _, _, err := NewSSHConfigManager(path).Add("added", SSHHostFields{HostName: &hostname}, SSHWriteOptions{}); err != nil {
				t.Fatal(err)
			}
			for host, want := range before {
				if got := sshEffectiveConfig(t, path, host); got != want {
					t.Fatalf("effective configuration changed for %s", host)
				}
			}
			data, err := os.ReadFile(path)
			if err != nil || !strings.Contains(string(data), prefix) || !strings.HasSuffix(string(data), suffix) || !strings.HasPrefix(string(data), sshManagedBegin) {
				t.Fatalf("unmanaged content or placement changed: %s (%v)", data, err)
			}
		})
	}
}

func TestSSHRejectsPatternsStaleWritesAndAmbiguousMove(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	mgr := NewSSHConfigManager(path)
	hostname := "192.0.2.1"
	for _, name := range []string{"*", "a?", "!a"} {
		if _, _, err := mgr.Add(name, SSHHostFields{HostName: &hostname}, SSHWriteOptions{}); err == nil {
			t.Fatal(name)
		}
	}
	os.WriteFile(path, []byte("Host *\n User alice\n"), 0600)
	file, _ := mgr.Load()
	os.WriteFile(path, []byte("Host *\n User bob\n"), 0600)
	if _, _, err := mgr.Save(file, SSHWriteOptions{}); err == nil {
		t.Fatal("stale write accepted")
	}
	original := "Host before\n User alice\n" + sshManagedBegin + "\nHost server\n HostName 192.0.2.1\n" + sshManagedEnd + "\n User dependent\n"
	os.WriteFile(path, []byte(original), 0600)
	if _, _, err := mgr.Edit("server", SSHHostFields{User: &hostname}, SSHWriteOptions{}); err == nil {
		t.Fatal("ambiguous move accepted")
	}
	data, _ := os.ReadFile(path)
	if string(data) != original {
		t.Fatal("ambiguous file changed")
	}
	release, err := mgr.lock(false)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if _, _, err := mgr.Add("another", SSHHostFields{HostName: &hostname}, SSHWriteOptions{}); err == nil {
		t.Fatal("lock bypassed")
	}
}
