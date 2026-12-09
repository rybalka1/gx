package gx

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var errZMXMissing = errors.New("zmx is not installed")

type Companion struct {
	runner        Runner
	cfg           Config
	cache         *AssetCache
	stdout        io.Writer
	stderr        io.Writer
	home          string
	missingMarker func() string
}

type Version struct {
	Version string
	Raw     string
}

func NewCompanion(runner Runner, cfg Config, cache *AssetCache, stdout, stderr io.Writer) (*Companion, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("resolve home directory: %w", err)
	}
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	return &Companion{runner: runner, cfg: cfg, cache: cache, stdout: stdout, stderr: stderr, home: home, missingMarker: newMissingMarker}, nil
}

func (c *Companion) installer(host string) Installer {
	if host == "" {
		return newLocalInstaller(c.runner)
	}
	return newRemoteInstaller(c.runner, host)
}

func (c *Companion) Install(ctx context.Context, host string, force bool) (result error) {
	installer := c.installer(host)
	release, err := acquireLifecycleLock(ctx, installer)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, release()) }()
	ownership, err := c.ownership(ctx, installer)
	if err != nil {
		return err
	}
	if ownership == "unmanaged" && !force {
		return errors.New("refusing to replace unmanaged zmx files; use install --force")
	}
	if err := c.ensureNoLiveSessionsBeforeVersionChange(ctx, installer); err != nil {
		return err
	}
	platform, err := installer.Platform(ctx)
	if err != nil {
		return err
	}
	asset, ok := c.cfg.Assets[platform]
	if !ok {
		return fmt.Errorf("unsupported platform: %s/%s", platform.OS, platform.Arch)
	}

	if !force {
		if version, err := c.managedVersion(ctx, installer); err == nil && version.Version == c.cfg.ZMXVersion {
			return c.configure(ctx, installer)
		}
	}
	binary, err := c.cache.Binary(ctx, c.cfg.ZMXVersion, platform, asset)
	if err != nil {
		return err
	}
	binarySHA256, err := fileSHA256(binary)
	if err != nil {
		return fmt.Errorf("hash cached zmx binary: %w", err)
	}

	tmpName := fmt.Sprintf(".zmx-%s-%d.tmp", c.cfg.ZMXVersion, time.Now().UnixNano())
	putPath := filepath.Join(c.home, ".local", "bin", tmpName)
	if host != "" {
		putPath = ".local/bin/" + tmpName
	}
	if err := installer.Run(ctx, `mkdir -p "$HOME/.local/bin"`); err != nil {
		return fmt.Errorf("prepare install directory: %w", err)
	}
	if err := installer.Put(ctx, binary, putPath); err != nil {
		_ = installer.Run(ctx, `rm -f "`+tmpShellPath(tmpName)+`"`)
		return fmt.Errorf("upload zmx: %w", err)
	}

	tmpShell := "$HOME/.local/bin/" + tmpName
	temporaryVersion, err := c.versionAt(ctx, installer, tmpShell)
	if err != nil || temporaryVersion.Version != c.cfg.ZMXVersion {
		_ = installer.Run(ctx, `rm -f "`+tmpShell+`"`)
		if err != nil {
			return fmt.Errorf("verify uploaded zmx: %w", err)
		}
		return fmt.Errorf("uploaded zmx version is %s, want %s", temporaryVersion.Version, c.cfg.ZMXVersion)
	}
	script := publishScript(tmpName, c.cfg.ZMXVersion, binarySHA256)
	if err := installer.Run(ctx, script); err != nil {
		_ = installer.Run(ctx, `rm -f "`+tmpShellPath(tmpName)+`"`)
		return fmt.Errorf("publish zmx: %w", err)
	}
	version, err := c.version(ctx, installer)
	if err != nil {
		return fmt.Errorf("verify zmx installation: %w", err)
	}
	if version.Version != c.cfg.ZMXVersion {
		return fmt.Errorf("installed zmx version is %s, want %s", version.Version, c.cfg.ZMXVersion)
	}
	fmt.Fprintf(c.stdout, "installed zmx %s (%s/%s)%s\n", c.cfg.ZMXVersion, platform.OS, platform.Arch, targetSuffix(host))
	return nil
}

func (c *Companion) ensureNoLiveSessionsBeforeVersionChange(ctx context.Context, installer Installer) error {
	installed, err := c.version(ctx, installer)
	if err != nil || installed.Version == c.cfg.ZMXVersion {
		return nil
	}
	out, err := installer.Output(ctx, `"$HOME/.local/bin/zmx" list --short`)
	if err != nil {
		return fmt.Errorf("list zmx sessions before version change: %w", err)
	}
	names := nonEmptyLines(string(out))
	if len(names) > 0 {
		return fmt.Errorf("refusing to replace zmx %s while live zmx sessions exist: %s; close them before installing zmx %s", installed.Version, strings.Join(names, ", "), c.cfg.ZMXVersion)
	}
	return nil
}

func (c *Companion) Configure(ctx context.Context, host string) error {
	installer := c.installer(host)
	release, err := acquireLifecycleLock(ctx, installer)
	if err != nil {
		return err
	}
	return errors.Join(c.configure(ctx, installer), release())
}

func (c *Companion) configure(ctx context.Context, installer Installer) error {
	guard := ownershipPrelude() + `; if ! { test -n "$managed_sha" && test "$managed_sha" = "$actual_sha"; } || { { test -e "$HOME/.local/bin/zmx" || test -L "$HOME/.local/bin/zmx"; } && ! ` + wrapperMarkerCondition() + `; }; then printf '%s\n' 'refusing to replace unmanaged zmx files; run gx install --force' >&2; exit 1; fi`
	requireBin := `if ! test -x "$HOME/.local/bin/zmx.bin"; then printf '%s\n' 'zmx.bin is missing; run gx install first' >&2; exit 1; fi`
	script := "set -e\n" + guard + "\n" + requireBin + "\n" +
		publicationScript("", "", "", fmt.Sprintf("configure-%d", time.Now().UnixNano()))
	if err := installer.Run(ctx, script); err != nil {
		return fmt.Errorf("configure zmx wrapper: %w", err)
	}
	return nil
}

func configureScript(tmpName string) string {
	tmpPath := "$HOME/.local/bin/" + tmpName
	return strings.Join([]string{
		"mkdir -p \"$HOME/.local/bin\"",
		"printf %s " + shellQuote(zmxWrapper()) + " > \"" + tmpPath + "\"",
		"chmod 0755 \"" + tmpPath + "\"",
		"mv -f \"" + tmpPath + "\" \"$HOME/.local/bin/zmx\"",
	}, " && ")
}

func publishScript(binaryTmpName, version, binarySHA256 string) string {
	suffix := strings.TrimSuffix(strings.TrimPrefix(binaryTmpName, ".zmx-"), ".tmp")
	return publicationScript(binaryTmpName, version, binarySHA256, suffix)
}

// publicationScript учитывает отдельно backup и публикацию каждого файла.
func publicationScript(binaryTmpName, version, binarySHA256, suffix string) string {
	lines := []string{"set -e", "umask 077", `mkdir -p "$HOME/.local/bin" "$HOME/.local/state/gx"`,
		`bin="$HOME/.local/bin/zmx.bin"`, `wrapper="$HOME/.local/bin/zmx"`, `state="$HOME/.local/state/gx/managed-zmx"`}
	files := []string{"wrapper", "state"}
	if binaryTmpName != "" {
		files = append([]string{"bin"}, files...)
	}
	for _, f := range files {
		lines = append(lines, f+`_backup="$`+f+`.gx-`+suffix+`.bak"`, f+`_saved=0`, f+`_published=0`)
	}
	lines = append(lines, `state_tmp="$state.`+suffix+`.tmp"`, `wrapper_tmp="$HOME/.local/bin/.zmx-wrapper-`+suffix+`.tmp"`)
	rollback := `rollback() { status=$?; trap - EXIT; set +e; rm -f "$state_tmp" "$wrapper_tmp"; `
	for _, f := range files {
		rollback += `if test "$` + f + `_saved" = 1; then mv -f "$` + f + `_backup" "$` + f + `" || printf 'rollback failed; backup retained: %s\n' "$` + f + `_backup" >&2; elif test "$` + f + `_published" = 1; then rm -f "$` + f + `"; fi; `
	}
	lines = append(lines, rollback+`exit "$status"; }`, `trap rollback EXIT`, `trap 'exit 1' HUP INT TERM`)
	if binaryTmpName == "" {
		lines = append(lines, ownershipPrelude(), `version=$managed_version`, `binary_sha=$actual_sha`)
	} else {
		lines = append(lines, "version="+shellQuote(version), "binary_sha="+shellQuote(binarySHA256))
	}
	lines = append(lines, `printf %s `+shellQuote(zmxWrapper())+` > "$wrapper_tmp"`, `chmod 0755 "$wrapper_tmp"`,
		`printf '%s %s %s\n' "$version" "$binary_sha" `+shellQuote(wrapperDigest(zmxWrapper()))+` > "$state_tmp"`)
	for _, f := range files {
		lines = append(lines, `if test -e "$`+f+`" || test -L "$`+f+`"; then mv -f "$`+f+`" "$`+f+`_backup"; `+f+`_saved=1; fi`)
		source := `"$` + f + `_tmp"`
		if f == "bin" {
			source = `"$HOME/.local/bin/` + binaryTmpName + `"`
			lines = append(lines, "chmod 0755 "+source)
		}
		lines = append(lines, `mv -f `+source+` "$`+f+`"`, f+`_published=1`)
	}
	lines = append(lines, `"$wrapper" version >/dev/null`, `trap - EXIT HUP INT TERM`)
	for _, f := range files {
		lines = append(lines, `rm -f "$`+f+`_backup"`)
	}
	return strings.Join(lines, "\n")
}

func wrapperDigest(content string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(content))) }

func acquireLifecycleLock(ctx context.Context, installer Installer) (func() error, error) {
	token := newMissingMarker()
	path := `"$HOME/.local/state/gx/lifecycle.lock"`
	script := `set -e; umask 077; mkdir -p "$HOME/.local/state/gx"; if ! mkdir ` + path + `; then printf '%s\n' 'gx lifecycle lock busy: ~/.local/state/gx/lifecycle.lock; inspect owner before manual recovery' >&2; exit 1; fi; printf '%s\n' ` + shellQuote(token) + ` > ` + path + `/owner`
	if err := installer.Run(ctx, script); err != nil {
		return nil, fmt.Errorf("lock zmx lifecycle: %w", err)
	}
	return func() error {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		return installer.Run(cleanupCtx, `test "$(cat `+path+`/owner)" = `+shellQuote(token)+` && rm `+path+`/owner && rmdir `+path)
	}, nil
}

func (c *Companion) Uninstall(ctx context.Context, host string) (result error) {
	installer := c.installer(host)
	release, err := acquireLifecycleLock(ctx, installer)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, release()) }()
	script := ownershipPrelude() + "; if " + managedCondition() + `; then rm -f "$HOME/.local/bin/zmx" "$HOME/.local/bin/zmx.bin" "$HOME/.local/state/gx/managed-zmx"; ` +
		`elif test ! -e "$HOME/.local/bin/zmx" && test ! -L "$HOME/.local/bin/zmx" && test ! -e "$HOME/.local/bin/zmx.bin" && test ! -L "$HOME/.local/bin/zmx.bin"; then rm -f "$HOME/.local/state/gx/managed-zmx"; ` +
		`elif test -e "$HOME/.local/bin/zmx" || test -L "$HOME/.local/bin/zmx" || test -e "$HOME/.local/bin/zmx.bin" || test -L "$HOME/.local/bin/zmx.bin"; then printf '%s\n' 'refusing to remove unmanaged zmx files' >&2; exit 1; fi`
	if err := c.installer(host).Run(ctx, script); err != nil {
		return fmt.Errorf("uninstall zmx: %w", err)
	}
	fmt.Fprintf(c.stdout, "removed gx-managed zmx files%s\n", targetSuffix(host))
	return nil
}

func (c *Companion) Version(ctx context.Context, host string) (Version, error) {
	return c.version(ctx, c.installer(host))
}

func (c *Companion) version(ctx context.Context, installer Installer) (Version, error) {
	return c.versionAt(ctx, installer, "$HOME/.local/bin/zmx")
}

func (c *Companion) versionAt(ctx context.Context, installer Installer, path string) (Version, error) {
	out, err := installer.Output(ctx, `"`+path+`" version`)
	if err != nil {
		return Version{}, err
	}
	version, err := parseZMXVersion(string(out))
	if err != nil {
		return Version{}, err
	}
	return Version{Version: version, Raw: strings.TrimSpace(string(out))}, nil
}

func (c *Companion) managedVersion(ctx context.Context, installer Installer) (Version, error) {
	script := ownershipPrelude() + "; if " + managedCondition() + `; then "$HOME/.local/bin/zmx" version; else exit 1; fi`
	out, err := installer.Output(ctx, script)
	if err != nil {
		return Version{}, err
	}
	version, err := parseZMXVersion(string(out))
	if err != nil {
		return Version{}, err
	}
	return Version{Version: version, Raw: strings.TrimSpace(string(out))}, nil
}

func (c *Companion) ownership(ctx context.Context, installer Installer) (string, error) {
	out, err := installer.Output(ctx, ownershipScript())
	if err != nil {
		return "", fmt.Errorf("inspect zmx ownership: %w", err)
	}
	value := strings.TrimSpace(string(out))
	if value != "managed" && value != "empty" && value != "unmanaged" {
		return "", fmt.Errorf("unexpected zmx ownership result %q", value)
	}
	return value, nil
}

func ownershipScript() string {
	// empty = nothing to protect: no files, orphan state only, or gx wrapper without a runnable bin.
	// unmanaged = foreign wrapper/binary or replaced managed binary (sha mismatch).
	return ownershipPrelude() + "; if " + managedCondition() + `; then echo managed; ` +
		`elif test ! -e "$HOME/.local/bin/zmx" && test ! -L "$HOME/.local/bin/zmx" && test ! -e "$HOME/.local/bin/zmx.bin" && test ! -L "$HOME/.local/bin/zmx.bin"; then echo empty; ` +
		`elif ` + wrapperMarkerCondition() + ` && test ! -e "$HOME/.local/bin/zmx.bin" && test ! -L "$HOME/.local/bin/zmx.bin"; then echo empty; ` +
		`else echo unmanaged; fi`
}

func ownershipPrelude() string {
	return `gx_hash() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi; }; managed_version= managed_sha= managed_wrapper_sha= actual_sha= actual_wrapper_sha=; if test -f "$HOME/.local/state/gx/managed-zmx"; then read -r managed_version managed_sha managed_wrapper_sha < "$HOME/.local/state/gx/managed-zmx" || :; fi; if test -f "$HOME/.local/bin/zmx.bin" && ! test -L "$HOME/.local/bin/zmx.bin"; then actual_sha=$(gx_hash "$HOME/.local/bin/zmx.bin") || exit; actual_sha=${actual_sha%% *}; fi; if test -f "$HOME/.local/bin/zmx" && ! test -L "$HOME/.local/bin/zmx"; then actual_wrapper_sha=$(gx_hash "$HOME/.local/bin/zmx") || exit; actual_wrapper_sha=${actual_wrapper_sha%% *}; fi`
}

func wrapperMarkerCondition() string {
	return `(test -n "$actual_wrapper_sha" && { if test -n "$managed_wrapper_sha"; then test "$actual_wrapper_sha" = "$managed_wrapper_sha"; else ` +
		`test "$actual_wrapper_sha" = ` + shellQuote(wrapperDigest(legacyWrapperV2())) + ` || test "$actual_wrapper_sha" = ` + shellQuote(wrapperDigest(legacyWrapperV3())) + ` || test "$actual_wrapper_sha" = ` + shellQuote(wrapperDigest(zmxWrapper())) + `; fi; })`
}

func managedCondition() string {
	return wrapperMarkerCondition() + ` && test -n "$managed_sha" && test "$managed_sha" = "$actual_sha"`
}

func tmpShellPath(name string) string {
	return "$HOME/.local/bin/" + name
}

func (c *Companion) List(ctx context.Context, host string) error {
	return c.installer(host).Run(ctx, `"$HOME/.local/bin/zmx" list`)
}

func (c *Companion) Kill(ctx context.Context, session, host string) error {
	if session == "" {
		return errors.New("session cannot be empty")
	}
	return c.installer(host).Run(ctx, `"$HOME/.local/bin/zmx" kill `+shellQuote(session))
}

func (c *Companion) Doctor(ctx context.Context, host string) error {
	installer := c.installer(host)
	platform, err := installer.Platform(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(c.stdout, "platform: %s/%s%s\n", platform.OS, platform.Arch, targetSuffix(host))
	version, err := c.version(ctx, installer)
	if err != nil {
		fmt.Fprintln(c.stdout, "zmx: missing or not runnable")
	} else {
		fmt.Fprintf(c.stdout, "zmx: %s\n", version.Version)
	}
	ownership, err := c.ownership(ctx, installer)
	if err != nil {
		return err
	}
	fmt.Fprintf(c.stdout, "managed zmx: %s\n", ownership)
	if _, ok := c.cfg.Assets[platform]; !ok {
		return fmt.Errorf("no pinned zmx asset for %s/%s", platform.OS, platform.Arch)
	}
	fmt.Fprintf(c.stdout, "pinned zmx: %s\n", c.cfg.ZMXVersion)
	return nil
}

func (c *Companion) Attach(ctx context.Context, target SessionTarget, command []string) error {
	return c.attach(ctx, target, command, true)
}

func (c *Companion) attachInteractive(ctx context.Context, target SessionTarget, command []string) error {
	err := c.attach(ctx, target, command, false)
	if err == nil || exitCode(err) != 127 {
		return err
	}
	if _, probeErr := c.shortSessionNames(ctx, target.Host); errors.Is(probeErr, errZMXMissing) {
		return errZMXMissing
	}
	return err
}

// localZMXAttach выбирает, как запустить локальный zmx attach.
// Долгоживущий client сохраняет ZMX_SESSION_PREFIX: daemon и shell сессии наследуют его.
// Вызов из уже открытой session передаёт логическое имя и очищает prefix только у этого
// процесса. Иначе zmx 1.0.2 при switch снова вызовет getSeshName и удвоит prefix.
func localZMXAttach(home string, target SessionTarget, command []string) (string, []string) {
	binary := filepath.Join(home, ".local", "bin", "zmx")
	args := []string{"attach"}
	if target.Labels != "" {
		args = append(args, "--labels", target.Labels)
	}
	args = append(args, target.Session)
	args = append(args, command...)
	if os.Getenv("ZMX_SESSION") != "" && os.Getenv("ZMX_SESSION_PREFIX") != "" {
		return "env", append([]string{"ZMX_SESSION_PREFIX=", binary}, args...)
	}
	return binary, args
}

func (c *Companion) attach(ctx context.Context, target SessionTarget, command []string, captureMissing bool) error {
	if target.Session == "" {
		return errors.New("session cannot be empty")
	}
	if target.Host == "" {
		if len(command) > 0 || target.Labels != "" {
			if err := c.installer("").Run(ctx, prepareSwitchScript(target, command)); err != nil {
				return fmt.Errorf("prepare session switch: %w", err)
			}
		}
		name, args := localZMXAttach(c.home, target, command)
		if err := c.runner.Run(ctx, name, args...); err != nil {
			return fmt.Errorf("attach locally: %w", err)
		}
		return nil
	}
	marker := c.missingMarker()
	script := `if test -x "$HOME/.local/bin/zmx" && test -x "$HOME/.local/bin/zmx.bin"; then `
	script += prepareSwitchScript(target, command) + "; "
	script += "gx_attach_session=" + shellQuote(target.Session) + `; if test -n "${ZMX_SESSION:-}" && test -n "${ZMX_SESSION_PREFIX:-}"; then export ZMX_SESSION_PREFIX=; fi; exec "$HOME/.local/bin/zmx" attach `
	if target.Labels != "" {
		script += "--labels " + shellQuote(target.Labels) + " "
	}
	script += `"$gx_attach_session"`
	for _, arg := range command {
		script += " " + shellQuote(arg)
	}
	script += `; else printf '%s\n%s\n' ` + shellQuote(marker) + " " + shellQuote("zmx is not installed; run: gx install "+target.Host) + ` >&2; exit 127; fi`
	if !captureMissing {
		if err := c.runner.Run(ctx, "ssh", "-tt", target.Host, "sh -lc "+shellQuote(script)); err != nil {
			return fmt.Errorf("attach %s: %w", target.Host, err)
		}
		return nil
	}
	stderr, err := runCapture(ctx, c.runner, "ssh", "-tt", target.Host, "sh -lc "+shellQuote(script))
	if err != nil {
		if isMissingZMX(err, stderr, marker) {
			return errZMXMissing
		}
		return fmt.Errorf("attach %s: %w", target.Host, err)
	}
	return nil
}

func exitCode(err error) int {
	type exitCoder interface {
		ExitCode() int
	}
	var exitError exitCoder
	if errors.As(err, &exitError) {
		return exitError.ExitCode()
	}
	return -1
}

func runCapture(ctx context.Context, runner Runner, name string, args ...string) (string, error) {
	if capturing, ok := runner.(CapturingRunner); ok {
		return capturing.RunCapture(ctx, name, args...)
	}
	return "", runner.Run(ctx, name, args...)
}

func isMissingZMX(err error, output, marker string) bool {
	return exitCode(err) == 127 && strings.Contains(output, marker)
}

func newMissingMarker() string {
	var random [8]byte
	if _, err := rand.Read(random[:]); err != nil {
		// Prefer a unique per-process fallback over a fixed string that remotes could forge.
		return fmt.Sprintf("__GX_ZMX_MISSING_%d_%d__", time.Now().UnixNano(), os.Getpid())
	}
	return "__GX_ZMX_MISSING_" + hex.EncodeToString(random[:]) + "__"
}

func targetSuffix(host string) string {
	if host == "" {
		return " locally"
	}
	return " on " + host
}

// prepareSwitchScript исполняется на целевом хосте до передачи терминала.
func prepareSwitchScript(target SessionTarget, command []string) string {
	if len(command) == 0 && target.Labels == "" {
		return ":"
	}
	script := `if test -n "${ZMX_SESSION:-}"; then gx_full="${ZMX_SESSION_PREFIX:-}"` + shellQuote(target.Session) + `; gx_names=$("$HOME/.local/bin/zmx" list --short) || exit; if ! printf '%s\n' "$gx_names" | grep -Fx -- "$gx_full" >/dev/null; then `
	bootstrap := `exec "${SHELL:-/bin/sh}" -l`
	if len(command) > 0 {
		bootstrap = "exec"
		for _, arg := range command {
			bootstrap += " " + shellQuote(arg)
		}
	}
	// run получает единый script аргумент для sh; command сохраняет собственные границы argv.
	script += `"$HOME/.local/bin/zmx" run ` + shellQuote(target.Session) + ` -d exec sh -lc ` + shellQuote(bootstrap) + ` || exit; fi; `
	if target.Labels != "" {
		script += `"$HOME/.local/bin/zmx" set ` + shellQuote(target.Session) + ` ` + shellQuote(target.Labels) + ` || exit; `
	}
	return script + `fi`
}
