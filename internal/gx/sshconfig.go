package gx

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
)

const (
	sshManagedBegin = "# >>> gx managed >>>"
	sshManagedEnd   = "# <<< gx managed <<<"
)

var errSSHHostNotFound = errors.New("ssh host not found in gx managed block")

// SSHHostEntry is a literal Host alias inside the gx managed block.
type SSHHostEntry struct {
	Name          string
	HostName      string
	User          string
	Port          string
	IdentityFiles []string
	ProxyJump     string
	Extra         []string // opaque lines inside the Host block
}

// SSHHostFields are whitelist fields for add/edit.
type SSHHostFields struct {
	HostName     *string
	User         *string
	Port         *string
	IdentityFile *string
	ProxyJump    *string
}

// SSHConfigFile is ~/.ssh/config split around the single gx managed block.
type SSHConfigFile struct {
	Prefix []string
	Hosts  []SSHHostEntry
	Suffix []string
	// HadManagedBlock is true when markers were present on load (even if empty).
	HadManagedBlock  bool
	original         []byte
	existed          bool
	resetContext     bool
	endedWithNewline bool
}

// SSHConfigManager edits a single OpenSSH config file.
type SSHConfigManager struct {
	Path string
	Now  func() time.Time
}

type SSHWriteOptions struct {
	DryRun bool
	Yes    bool
	Adopt  bool
	Diff   io.Writer
}

type unmanagedHost struct {
	Name     string
	Entry    SSHHostEntry
	Start    int // line index in Prefix or Suffix
	End      int // exclusive
	InPrefix bool
}

func NewSSHConfigManager(path string) *SSHConfigManager {
	return &SSHConfigManager{
		Path: path,
		Now:  func() time.Time { return time.Now().UTC() },
	}
}

func DefaultSSHConfigPath(home string) string {
	return filepath.Join(home, ".ssh", "config")
}

func ParseSSHConfig(data []byte) (*SSHConfigFile, error) {
	text := string(data)
	// Preserve exact line endings by splitting on \n and keeping \r on lines.
	rawLines := strings.Split(text, "\n")
	if text == "" {
		rawLines = nil
	}
	// If file ends with \n, Split yields a trailing empty string; keep it as an empty line
	// only when the original ended with newline — for round-trip we track via join.
	endedWithNewline := strings.HasSuffix(text, "\n")
	if endedWithNewline && len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}

	begin := -1
	end := -1
	for i, line := range rawLines {
		trimmed := strings.TrimSpace(line)
		if trimmed == sshManagedBegin {
			if begin >= 0 {
				return nil, errors.New("multiple gx managed begin markers in ssh config")
			}
			begin = i
		}
		if trimmed == sshManagedEnd {
			if end >= 0 {
				return nil, errors.New("multiple gx managed end markers in ssh config")
			}
			end = i
		}
	}
	if begin >= 0 && end < 0 {
		return nil, errors.New("gx managed begin marker without end marker")
	}
	if end >= 0 && begin < 0 {
		return nil, errors.New("gx managed end marker without begin marker")
	}
	if begin >= 0 && end < begin {
		return nil, errors.New("gx managed end marker before begin marker")
	}

	file := &SSHConfigFile{original: bytes.Clone(data), existed: true, endedWithNewline: endedWithNewline}
	if begin < 0 {
		file.Prefix = append([]string(nil), rawLines...)
		return file, nil
	}

	file.HadManagedBlock = true
	file.Prefix = append([]string(nil), rawLines[:begin]...)
	managed := rawLines[begin+1 : end]
	file.Suffix = append([]string(nil), rawLines[end+1:]...)

	if len(managed) >= 2 && managed[len(managed)-2] == "# gx context reset" && managed[len(managed)-1] == "Host *" {
		file.resetContext = true
		managed = managed[:len(managed)-2]
	}
	hosts, err := parseManagedHosts(managed)
	if err != nil {
		return nil, err
	}
	file.Hosts = hosts
	return file, nil
}

func parseManagedHosts(lines []string) ([]SSHHostEntry, error) {
	var hosts []SSHHostEntry
	var current *SSHHostEntry

	flush := func() {
		if current != nil {
			hosts = append(hosts, *current)
			current = nil
		}
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			if current != nil {
				current.Extra = append(current.Extra, line)
			}
			// Leading blank/comment before first Host is dropped on render;
			// keep only inside Host via Extra. Outside Host in managed: ignore.
			continue
		}

		key, value, ok := splitSSHDirective(trimmed)
		if !ok {
			if current != nil {
				current.Extra = append(current.Extra, line)
			}
			continue
		}

		if strings.EqualFold(key, "Host") {
			flush()
			tokens := strings.Fields(value)
			if len(tokens) != 1 || sshHostIsPattern(tokens[0]) {
				return nil, fmt.Errorf("gx managed block only supports a single literal Host alias, got %q", value)
			}
			name := tokens[0]
			if err := validateHost(name); err != nil {
				return nil, fmt.Errorf("invalid Host in gx managed block: %w", err)
			}
			if indexOfHost(hosts, name) >= 0 {
				return nil, fmt.Errorf("duplicate Host %q in gx managed block", name)
			}
			current = &SSHHostEntry{Name: name}
			continue
		}
		if current == nil {
			return nil, fmt.Errorf("directive %q outside Host in gx managed block", key)
		}
		if isManagedSSHKey(key) {
			decoded, err := decodeSSHValue(value)
			if err != nil {
				return nil, err
			}
			value = decoded
		}
		if strings.EqualFold(key, "RemoteCommand") {
			// Preserve as opaque Extra; add/edit never create this.
			current.Extra = append(current.Extra, line)
			continue
		}
		switch {
		case strings.EqualFold(key, "HostName"):
			current.HostName = value
		case strings.EqualFold(key, "User"):
			current.User = value
		case strings.EqualFold(key, "Port"):
			current.Port = value
		case strings.EqualFold(key, "IdentityFile"):
			current.IdentityFiles = append(current.IdentityFiles, value)
		case strings.EqualFold(key, "ProxyJump"):
			current.ProxyJump = value
		default:
			current.Extra = append(current.Extra, line)
		}
	}
	flush()
	return hosts, nil
}

func splitSSHDirective(line string) (key, value string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", false
	}
	// Support "Key value", "Key=value", and "Key = value".
	for i := 0; i < len(trimmed); i++ {
		ch := trimmed[i]
		if ch == '=' || ch == ' ' || ch == '\t' {
			key = trimmed[:i]
			rest := strings.TrimSpace(trimmed[i:])
			rest = strings.TrimPrefix(rest, "=")
			value = strings.TrimSpace(rest)
			if key == "" {
				return "", "", false
			}
			return key, value, true
		}
	}
	return trimmed, "", true
}

func firstSSHToken(value string) string {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return ""
	}
	return fields[0]
}

func indexOfHost(hosts []SSHHostEntry, name string) int {
	for i, host := range hosts {
		if host.Name == name {
			return i
		}
	}
	return -1
}

func sshHostIsPattern(name string) bool {
	return strings.ContainsAny(name, "*?!")
}

func (f *SSHConfigFile) Render() []byte {
	var b strings.Builder
	writeLines := func(lines []string) {
		for _, line := range lines {
			b.WriteString(line)
			b.WriteByte('\n')
		}
	}
	b.WriteString(sshManagedBegin)
	b.WriteByte('\n')
	for _, host := range f.Hosts {
		writeLines(renderHostEntry(host))
	}
	b.WriteString("# gx context reset\nHost *\n")
	b.WriteString(sshManagedEnd)
	b.WriteByte('\n')
	writeLines(f.Prefix)
	if f.resetContext && len(f.Prefix) > 0 {
		b.WriteString("Host *\n")
	}
	writeLines(f.Suffix)
	out := b.String()
	if f.existed && len(f.original) > 0 && !f.endedWithNewline && (len(f.Prefix) > 0 || len(f.Suffix) > 0) {
		out = strings.TrimSuffix(out, "\n")
	}
	return []byte(out)
}

func renderHostEntry(host SSHHostEntry) []string {
	lines := []string{"Host " + host.Name}
	appendKV := func(key, value string) {
		if value != "" {
			lines = append(lines, "    "+key+" "+quoteSSHValue(value))
		}
	}
	appendKV("HostName", host.HostName)
	appendKV("User", host.User)
	appendKV("Port", host.Port)
	for _, identity := range host.IdentityFiles {
		appendKV("IdentityFile", identity)
	}
	appendKV("ProxyJump", host.ProxyJump)
	lines = append(lines, host.Extra...)
	return lines
}

func (f *SSHConfigFile) findHost(name string) int {
	for i, host := range f.Hosts {
		if host.Name == name {
			return i
		}
	}
	return -1
}

func (e SSHHostEntry) sameManagedFields(other SSHHostEntry) bool {
	return e.Name == other.Name &&
		e.HostName == other.HostName &&
		e.User == other.User &&
		e.Port == other.Port &&
		slices.Equal(e.IdentityFiles, other.IdentityFiles) &&
		e.ProxyJump == other.ProxyJump
}

func validateSSHField(name, value string) error {
	if value == "" {
		return nil
	}
	if strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return fmt.Errorf("ssh %s cannot contain control characters", name)
	}
	return nil
}

func validateSSHFields(fields SSHHostFields) error {
	checks := []struct {
		name  string
		value *string
	}{
		{"HostName", fields.HostName},
		{"User", fields.User},
		{"Port", fields.Port},
		{"IdentityFile", fields.IdentityFile},
		{"ProxyJump", fields.ProxyJump},
	}
	for _, check := range checks {
		if check.value == nil {
			continue
		}
		if err := validateSSHField(check.name, *check.value); err != nil {
			return err
		}
	}
	return nil
}

func applyFields(entry *SSHHostEntry, fields SSHHostFields) {
	if fields.HostName != nil {
		entry.HostName = *fields.HostName
	}
	if fields.User != nil {
		entry.User = *fields.User
	}
	if fields.Port != nil {
		entry.Port = *fields.Port
	}
	if fields.IdentityFile != nil {
		entry.IdentityFiles = nil
		if *fields.IdentityFile != "" {
			entry.IdentityFiles = []string{*fields.IdentityFile}
		}
	}
	if fields.ProxyJump != nil {
		entry.ProxyJump = *fields.ProxyJump
	}
}

func fieldsToEntry(name string, fields SSHHostFields) SSHHostEntry {
	entry := SSHHostEntry{Name: name}
	applyFields(&entry, fields)
	return entry
}

func (m *SSHConfigManager) Load() (*SSHConfigFile, error) {
	data, err := os.ReadFile(m.Path)
	if err != nil {
		if os.IsNotExist(err) {
			return &SSHConfigFile{}, nil
		}
		return nil, err
	}
	return ParseSSHConfig(data)
}

func (m *SSHConfigManager) Save(file *SSHConfigFile, opts SSHWriteOptions) (changed bool, backupPath string, err error) {
	release, err := m.lock(opts.DryRun)
	if err != nil {
		return false, "", err
	}
	defer release()
	return m.save(file, opts)
}

func (m *SSHConfigManager) save(file *SSHConfigFile, opts SSHWriteOptions) (changed bool, backupPath string, err error) {
	if file.HadManagedBlock && !file.resetContext {
		for _, line := range file.Suffix {
			key, _, ok := splitSSHDirective(line)
			if !ok {
				continue
			}
			if !strings.EqualFold(key, "Host") && !strings.EqualFold(key, "Match") {
				return false, "", errors.New("ambiguous directives after managed block; add an explicit Host boundary before moving it")
			}
			break
		}
	}

	desired := file.Render()
	var current []byte
	current, err = os.ReadFile(m.Path)
	if err != nil && !os.IsNotExist(err) {
		return false, "", err
	}
	if (err == nil) != file.existed || !bytes.Equal(current, file.original) {
		return false, "", errors.New("ssh config changed externally; retry")
	}
	if err == nil && bytes.Equal(current, desired) {
		return false, "", nil
	}
	if opts.DryRun {
		if opts.Diff != nil {
			_, _ = io.WriteString(opts.Diff, unifiedDiff(m.Path, string(current), string(desired)))
		}
		return true, "", nil
	}

	if err := os.MkdirAll(filepath.Dir(m.Path), 0o700); err != nil {
		return false, "", err
	}

	mode := os.FileMode(0o600)
	if info, statErr := os.Stat(m.Path); statErr == nil {
		mode = info.Mode().Perm()
		now := m.Now()
		if now.IsZero() {
			now = time.Now().UTC()
		}
		backupPath = m.Path + ".gx-backup-" + now.Format("20060102-150405") + "-" + fmt.Sprintf("%d", now.UnixNano()%1_000_000_000)
		if copyErr := copyFile(m.Path, backupPath, mode); copyErr != nil {
			return false, "", fmt.Errorf("backup ssh config: %w", copyErr)
		}
	}

	tmp, err := os.CreateTemp(filepath.Dir(m.Path), ".gx-sshconfig-*")
	if err != nil {
		return false, backupPath, err
	}
	tmpName := tmp.Name()
	defer func() {
		_ = os.Remove(tmpName)
	}()
	if _, err := tmp.Write(desired); err != nil {
		_ = tmp.Close()
		return false, backupPath, err
	}
	if err := tmp.Chmod(mode); err != nil {
		_ = tmp.Close()
		return false, backupPath, err
	}
	if err := tmp.Close(); err != nil {
		return false, backupPath, err
	}
	latest, readErr := os.ReadFile(m.Path)
	if (readErr == nil) != file.existed || (readErr != nil && !os.IsNotExist(readErr)) || !bytes.Equal(latest, current) {
		return false, backupPath, errors.New("ssh config changed externally before publication; backup retained")
	}
	if err := os.Rename(tmpName, m.Path); err != nil {
		return false, backupPath, err
	}
	return true, backupPath, nil
}

func copyFile(src, dst string, mode os.FileMode) error {
	in, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, in, mode)
}

func unifiedDiff(path, before, after string) string {
	beforeLines := splitDiffLines(before)
	afterLines := splitDiffLines(after)
	var b strings.Builder
	fmt.Fprintf(&b, "--- %s\n+++ %s\n", path, path)
	// Simple full-file hunk for clarity and testability.
	fmt.Fprintf(&b, "@@ -1,%d +1,%d @@\n", len(beforeLines), len(afterLines))
	for _, line := range beforeLines {
		b.WriteString("-")
		b.WriteString(line)
		b.WriteByte('\n')
	}
	for _, line := range afterLines {
		b.WriteString("+")
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return b.String()
}

func splitDiffLines(s string) []string {
	if s == "" {
		return nil
	}
	lines := strings.Split(s, "\n")
	if strings.HasSuffix(s, "\n") && len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func entryHasRemoteCommand(entry SSHHostEntry) bool {
	for _, line := range entry.Extra {
		key, _, ok := splitSSHDirective(strings.TrimSpace(line))
		if ok && strings.EqualFold(key, "RemoteCommand") {
			return true
		}
	}
	return false
}

func rejectRemoteCommand(entry SSHHostEntry) error {
	if entryHasRemoteCommand(entry) {
		return errors.New("refusing to manage Host with RemoteCommand; edit ~/.ssh/config manually")
	}
	return nil
}

func (m *SSHConfigManager) Add(name string, fields SSHHostFields, opts SSHWriteOptions) (changed bool, backupPath string, err error) {
	release, lockErr := m.lock(opts.DryRun)
	if lockErr != nil {
		return false, "", lockErr
	}
	defer release()
	if sshHostIsPattern(name) || strings.ContainsAny(name, "\"'\\#=") {
		return false, "", errors.New("managed alias must be a literal Host name")
	}
	if err := validateHost(name); err != nil {
		return false, "", err
	}
	if fields.HostName == nil || strings.TrimSpace(*fields.HostName) == "" {
		return false, "", errors.New("host add requires --hostname")
	}
	if err := validateSSHFields(fields); err != nil {
		return false, "", err
	}

	file, err := m.Load()
	if err != nil {
		return false, "", err
	}

	if idx := file.findHost(name); idx >= 0 {
		desired := file.Hosts[idx]
		applyFields(&desired, fields)
		if desired.sameManagedFields(file.Hosts[idx]) {
			return false, "", nil
		}
		return false, "", fmt.Errorf("host %q already exists in gx managed block; use gx host edit", name)
	}

	unmanaged, err := findUnmanagedLiteralHost(file, name)
	if err != nil {
		return false, "", err
	}
	if unmanaged != nil {
		if !opts.Adopt {
			return false, "", fmt.Errorf("host %q exists outside gx managed block; re-run with --adopt --yes to move it", name)
		}
		if !opts.Yes && !opts.DryRun {
			return false, "", errors.New("adopting an existing Host requires --yes (or --dry-run)")
		}
		entry := unmanaged.Entry
		if err := rejectRemoteCommand(entry); err != nil {
			return false, "", err
		}
		applyFields(&entry, fields)
		if strings.TrimSpace(entry.HostName) == "" {
			return false, "", errors.New("adopted host has no HostName; pass --hostname")
		}
		removeUnmanagedHost(file, *unmanaged)
		file.Hosts = append(file.Hosts, entry)
		return m.save(file, opts)
	}

	file.Hosts = append(file.Hosts, fieldsToEntry(name, fields))
	return m.save(file, opts)
}

func (m *SSHConfigManager) Edit(name string, fields SSHHostFields, opts SSHWriteOptions) (changed bool, backupPath string, err error) {
	release, lockErr := m.lock(opts.DryRun)
	if lockErr != nil {
		return false, "", lockErr
	}
	defer release()
	if sshHostIsPattern(name) || strings.ContainsAny(name, "\"'\\#=") {
		return false, "", errors.New("managed alias must be a literal Host name")
	}
	if err := validateHost(name); err != nil {
		return false, "", err
	}
	if fields.HostName == nil && fields.User == nil && fields.Port == nil && fields.IdentityFile == nil && fields.ProxyJump == nil {
		return false, "", errors.New("host edit requires at least one field flag")
	}
	if fields.HostName != nil && strings.TrimSpace(*fields.HostName) == "" {
		return false, "", errors.New("host edit --hostname cannot be empty")
	}
	if err := validateSSHFields(fields); err != nil {
		return false, "", err
	}

	file, err := m.Load()
	if err != nil {
		return false, "", err
	}

	idx := file.findHost(name)
	if idx < 0 {
		unmanaged, findErr := findUnmanagedLiteralHost(file, name)
		if findErr != nil {
			return false, "", findErr
		}
		if unmanaged != nil {
			if !opts.Adopt {
				return false, "", fmt.Errorf("host %q exists outside gx managed block; re-run with --adopt --yes to move it", name)
			}
			if !opts.Yes && !opts.DryRun {
				return false, "", errors.New("adopting an existing Host requires --yes (or --dry-run)")
			}
			entry := unmanaged.Entry
			if err := rejectRemoteCommand(entry); err != nil {
				return false, "", err
			}
			applyFields(&entry, fields)
			if strings.TrimSpace(entry.HostName) == "" {
				return false, "", errors.New("adopted host has no HostName; pass --hostname")
			}
			removeUnmanagedHost(file, *unmanaged)
			file.Hosts = append(file.Hosts, entry)
			return m.save(file, opts)
		}
		return false, "", fmt.Errorf("%w: %s", errSSHHostNotFound, name)
	}

	before := file.Hosts[idx]
	applyFields(&file.Hosts[idx], fields)
	if file.Hosts[idx].sameManagedFields(before) && sameExtra(file.Hosts[idx].Extra, before.Extra) {
		return false, "", nil
	}
	return m.save(file, opts)
}

func sameExtra(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (m *SSHConfigManager) Remove(name string, opts SSHWriteOptions) (changed bool, backupPath string, err error) {
	release, lockErr := m.lock(opts.DryRun)
	if lockErr != nil {
		return false, "", lockErr
	}
	defer release()
	if sshHostIsPattern(name) || strings.ContainsAny(name, "\"'\\#=") {
		return false, "", errors.New("managed alias must be a literal Host name")
	}
	if err := validateHost(name); err != nil {
		return false, "", err
	}
	if !opts.Yes && !opts.DryRun {
		return false, "", errors.New("host remove requires --yes (or --dry-run)")
	}

	file, err := m.Load()
	if err != nil {
		return false, "", err
	}
	idx := file.findHost(name)
	if idx < 0 {
		return false, "", fmt.Errorf("%w: %s", errSSHHostNotFound, name)
	}
	file.Hosts = append(file.Hosts[:idx], file.Hosts[idx+1:]...)
	return m.save(file, opts)
}

func (m *SSHConfigManager) List() ([]SSHHostEntry, error) {
	file, err := m.Load()
	if err != nil {
		return nil, err
	}
	return append([]SSHHostEntry(nil), file.Hosts...), nil
}

func (m *SSHConfigManager) Show(name string) (SSHHostEntry, error) {
	if err := validateHost(name); err != nil {
		return SSHHostEntry{}, err
	}
	file, err := m.Load()
	if err != nil {
		return SSHHostEntry{}, err
	}
	idx := file.findHost(name)
	if idx < 0 {
		return SSHHostEntry{}, fmt.Errorf("%w: %s", errSSHHostNotFound, name)
	}
	return file.Hosts[idx], nil
}

func findUnmanagedLiteralHost(file *SSHConfigFile, name string) (*unmanagedHost, error) {
	var found *unmanagedHost
	if h, err := scanUnmanagedHosts(file.Prefix, name, true); err != nil {
		return nil, err
	} else if h != nil {
		found = h
	}
	if h, err := scanUnmanagedHosts(file.Suffix, name, false); err != nil {
		return nil, err
	} else if h != nil {
		if found != nil {
			return nil, fmt.Errorf("host %q appears multiple times outside gx managed block; edit manually", name)
		}
		found = h
	}
	return found, nil
}

func scanUnmanagedHosts(lines []string, name string, inPrefix bool) (*unmanagedHost, error) {
	var found *unmanagedHost
	i := 0
	for i < len(lines) {
		trimmed := strings.TrimSpace(lines[i])
		key, value, ok := splitSSHDirective(trimmed)
		if !ok || !strings.EqualFold(key, "Host") {
			i++
			continue
		}
		tokens := strings.Fields(value)
		start := i
		i++
		for i < len(lines) {
			t := strings.TrimSpace(lines[i])
			k, _, ok := splitSSHDirective(t)
			if ok && strings.EqualFold(k, "Host") {
				break
			}
			if ok && strings.EqualFold(k, "Match") {
				break
			}
			i++
		}
		end := i
		literal := false
		for _, tok := range tokens {
			if sshHostIsPattern(tok) {
				continue
			}
			if tok == name {
				literal = true
				break
			}
		}
		if !literal {
			continue
		}
		if len(tokens) != 1 {
			return nil, fmt.Errorf("host %q is part of a multi-name or pattern Host block outside gx managed; edit manually", name)
		}
		entry, err := parseHostBlockLines(name, lines[start+1:end])
		if err != nil {
			return nil, err
		}
		candidate := &unmanagedHost{Name: name, Entry: entry, Start: start, End: end, InPrefix: inPrefix}
		if found != nil {
			return nil, fmt.Errorf("host %q appears multiple times outside gx managed block; edit manually", name)
		}
		found = candidate
	}
	return found, nil
}

func parseHostBlockLines(name string, lines []string) (SSHHostEntry, error) {
	entry := SSHHostEntry{Name: name}
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			entry.Extra = append(entry.Extra, line)
			continue
		}
		key, value, ok := splitSSHDirective(trimmed)
		if !ok {
			entry.Extra = append(entry.Extra, line)
			continue
		}
		if isManagedSSHKey(key) {
			decoded, err := decodeSSHValue(value)
			if err != nil {
				return SSHHostEntry{}, err
			}
			value = decoded
		}
		if strings.EqualFold(key, "RemoteCommand") {
			entry.Extra = append(entry.Extra, line)
			continue
		}
		switch {
		case strings.EqualFold(key, "HostName"):
			entry.HostName = value
		case strings.EqualFold(key, "User"):
			entry.User = value
		case strings.EqualFold(key, "Port"):
			entry.Port = value
		case strings.EqualFold(key, "IdentityFile"):
			entry.IdentityFiles = append(entry.IdentityFiles, value)
		case strings.EqualFold(key, "ProxyJump"):
			entry.ProxyJump = value
		default:
			entry.Extra = append(entry.Extra, line)
		}
	}
	return entry, nil
}

func removeUnmanagedHost(file *SSHConfigFile, host unmanagedHost) {
	if host.InPrefix {
		file.Prefix = append(append([]string(nil), file.Prefix[:host.Start]...), file.Prefix[host.End:]...)
		return
	}
	file.Suffix = append(append([]string(nil), file.Suffix[:host.Start]...), file.Suffix[host.End:]...)
}

func formatSSHHostShow(entry SSHHostEntry) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Host %s\n", entry.Name)
	write := func(key, value string) {
		if value != "" {
			fmt.Fprintf(&b, "  %s %s\n", key, value)
		}
	}
	write("HostName", entry.HostName)
	write("User", entry.User)
	write("Port", entry.Port)
	for _, identity := range entry.IdentityFiles {
		write("IdentityFile", quoteSSHValue(identity))
	}
	write("ProxyJump", entry.ProxyJump)
	for _, line := range entry.Extra {
		b.WriteString("  ")
		b.WriteString(strings.TrimSpace(line))
		b.WriteByte('\n')
	}
	return b.String()
}

func (m *SSHConfigManager) lock(dry bool) (func(), error) {
	if dry {
		return func() {}, nil
	}
	if info, err := os.Lstat(m.Path); err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("ssh config must be a regular file")
	}
	if err := os.MkdirAll(filepath.Dir(m.Path), 0700); err != nil {
		return nil, err
	}
	path := m.Path + ".gx-lock"
	if err := os.Mkdir(path, 0700); err != nil {
		return nil, fmt.Errorf("ssh config lock busy (%s): %w", path, err)
	}
	token := newMissingMarker()
	if err := os.WriteFile(filepath.Join(path, "owner"), []byte(token), 0600); err != nil {
		_ = os.Remove(path)
		return nil, err
	}
	return func() {
		data, err := os.ReadFile(filepath.Join(path, "owner"))
		if err == nil && string(data) == token {
			_ = os.Remove(filepath.Join(path, "owner"))
			_ = os.Remove(path)
		}
	}, nil
}

func isManagedSSHKey(key string) bool {
	switch strings.ToLower(key) {
	case "hostname", "user", "port", "identityfile", "proxyjump":
		return true
	}
	return false
}

func quoteSSHValue(value string) string {
	if !strings.ContainsAny(value, " \t\"'\\#") {
		return value
	}
	return "\"" + strings.NewReplacer("\\", "\\\\", "\"", "\\\"").Replace(value) + "\""
}

func decodeSSHValue(value string) (string, error) {
	var out strings.Builder
	var quote byte
	started := false
	ended := false
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if quote == 0 && ch == '#' && (!started || ended) {
			break
		}
		if quote == 0 && (ch == ' ' || ch == '\t') {
			ended = started
			continue
		}
		if ended {
			return "", fmt.Errorf("expected one OpenSSH value: %q", value)
		}
		started = true
		if ch == '\\' && i+1 < len(value) {
			next := value[i+1]
			// OpenSSH сохраняет неизвестные escape-последовательности;
			// пробел экранируется только вне кавычек.
			if next == '\'' || next == '"' || next == '\\' || (quote == 0 && next == ' ') {
				i++
				out.WriteByte(next)
				continue
			}
		}
		if ch == '"' || ch == '\'' {
			if quote == 0 {
				quote = ch
				continue
			}
			if quote == ch {
				quote = 0
				continue
			}
		}
		out.WriteByte(ch)
	}
	if quote != 0 {
		return "", fmt.Errorf("unterminated OpenSSH quote: %q", value)
	}
	result := out.String()
	if err := validateSSHField("value", result); err != nil {
		return "", err
	}
	return result, nil
}
