package gx

import (
	"bytes"
	"context"
	"fmt"
	"time"
)

func (c *Companion) doctorDetails(ctx context.Context, host string, sessions bool) error {
	installer := c.installer(host)
	script := `gx_dir=${ZMX_DIR:-${ZMX_HOME:-$HOME}/.local/state/zmx/run}; printf 'socket directory: %s\nlog directory: %s\n' "$gx_dir" "$gx_dir/logs"; if test -d "$gx_dir"; then ls -ldn "$gx_dir"; fi; `
	for _, lock := range []struct{ name, path string }{
		{"lifecycle", ".local/state/gx/lifecycle.lock"},
		{"ssh config", ".ssh/config.gx-lock"},
	} {
		script += `gx_lock="$HOME/` + lock.path + `"; printf '%s (%s): ' ` + shellQuote(lock.name+" lock") + ` "$gx_lock"; if test -e "$gx_lock" || test -L "$gx_lock"; then printf 'present, owner='; if test -f "$gx_lock/owner"; then cat "$gx_lock/owner"; else printf unknown; fi; printf '\n'; else echo free; fi; `
	}
	out, err := installer.Output(ctx, script)
	if err != nil {
		return err
	}
	fmt.Fprint(c.stdout, string(out))
	for _, shell := range []string{"bash", "zsh", "fish"} {
		c.doctorHook(ctx, installer, shell)
	}
	if !sessions {
		return nil
	}
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	names, err := c.shortSessionNames(probeCtx, host)
	if err != nil {
		if probeCtx.Err() == nil {
			return err
		}
		fmt.Fprintln(c.stdout, "session capabilities: list unavailable; total time budget exhausted; daemon version unknown")
		return nil
	}
	for _, name := range names {
		if probeCtx.Err() != nil {
			fmt.Fprintln(c.stdout, "session capabilities: total time budget exhausted")
			break
		}
		_, err := installer.Output(probeCtx, `ZMX_SESSION_PREFIX= "$HOME/.local/bin/zmx" print-env `+shellQuote(name))
		if err != nil {
			fmt.Fprintf(c.stdout, "%s print-env: unavailable (%v); daemon version unknown\n", name, err)
		} else {
			fmt.Fprintf(c.stdout, "%s print-env: available\n", name)
		}
	}
	return nil
}

func (c *Companion) doctorHook(ctx context.Context, installer Installer, shell string) {
	script := hookPathScript(shell) + `; printf '%s\000' "$gx_rc"; if test -L "$gx_rc" || { test -e "$gx_rc" && ! test -f "$gx_rc"; }; then printf 'unsupported\000'; elif test -f "$gx_rc"; then printf 'regular\000'; cat "$gx_rc"; else printf 'missing\000'; fi`
	out, err := installer.Output(ctx, script)
	if err != nil {
		fmt.Fprintf(c.stdout, "%s env hook: unavailable (%v)\n", shell, err)
		return
	}
	fields := bytes.SplitN(out, []byte{0}, 3)
	if len(fields) != 3 {
		fmt.Fprintf(c.stdout, "%s env hook: unavailable (invalid inspection response)\n", shell)
		return
	}
	status := "absent"
	if string(fields[1]) == "unsupported" {
		status = "unsupported file type"
	} else if bytes.Contains(fields[2], []byte(hookBegin)) || bytes.Contains(fields[2], []byte(hookEnd)) {
		hook, _ := envHook(shell)
		if _, err := planHook(fields[2], hook, false); err != nil {
			status = "modified"
		} else {
			status = "installed (activation depends on shell)"
		}
	}
	fmt.Fprintf(c.stdout, "%s env hook (%s): %s\n", shell, fields[0], status)
}
