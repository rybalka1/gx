package gx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
)

type configureOptions struct {
	Shell                          string
	EnvHook, RemoveEnvHook, DryRun bool
}

const hookBegin = "# >>> gx env hook >>>"
const hookEnd = "# <<< gx env hook <<<"

func envHook(shell string) (string, error) {
	common := `_gx_env_failed=
_gx_env_prompt() {
    local gx_status=$?
    case $- in *i*) ;; *) return "$gx_status" ;; esac
    if test "${EUID:-$(id -u)}" = 0 || test -z "${ZMX_SESSION:-}"; then return "$gx_status"; fi
    local gx_ns=${ZMX_DIR:-${ZMX_HOME:-$HOME}/.local/state/zmx/run}
    if test "${_gx_env_ns:-}" != "$gx_ns" || test "${_gx_env_session:-}" != "$ZMX_SESSION"; then
        _gx_env_failed=; _gx_env_ns=$gx_ns; _gx_env_session=$ZMX_SESSION
    fi
    if test -n "${_gx_env_failed:-}"; then return "$gx_status"; fi
    local gx_env
    if gx_env=$(ZMX_SESSION_PREFIX= "$HOME/.local/bin/zmx" print-env -s "$ZMX_SESSION" 2>/dev/null); then
        eval "$gx_env"
    else
        _gx_env_failed=1
    fi
    return "$gx_status"
}
`
	switch shell {
	case "bash":
		return hookBegin + "\n" + common + `if [[ $(declare -p PROMPT_COMMAND 2>/dev/null) == "declare -a"* ]]; then
    _gx_env_found=
    for _gx_env_item in "${PROMPT_COMMAND[@]}"; do
        if [[ $_gx_env_item == _gx_env_prompt ]]; then _gx_env_found=1; fi
    done
    if [[ -z $_gx_env_found ]]; then PROMPT_COMMAND=(_gx_env_prompt "${PROMPT_COMMAND[@]}"); fi
    unset _gx_env_found _gx_env_item
else
    case ${PROMPT_COMMAND:-} in
        _gx_env_prompt|_gx_env_prompt\;*) ;;
        *) PROMPT_COMMAND="_gx_env_prompt${PROMPT_COMMAND:+; $PROMPT_COMMAND}" ;;
    esac
fi
` + hookEnd + "\n", nil
	case "zsh":
		return hookBegin + "\n" + common + `typeset -ga precmd_functions
precmd_functions=(_gx_env_prompt ${precmd_functions:#_gx_env_prompt})
` + hookEnd + "\n", nil
	case "fish":
		return hookBegin + "\n" + `set -g _gx_env_failed ''
function _gx_env_prompt --on-event fish_prompt
    set -l gx_status $status
    if not status is-interactive; or test (id -u) = 0; or not set -q ZMX_SESSION; or test -z "$ZMX_SESSION"
        return $gx_status
    end
    set -l gx_ns "$ZMX_DIR"
    if test -z "$gx_ns"
        set -l gx_home "$ZMX_HOME"
        if test -z "$gx_home"; set gx_home "$HOME"; end
        set gx_ns "$gx_home/.local/state/zmx/run"
    end
    if test "$_gx_env_ns" != "$gx_ns"; or test "$_gx_env_session" != "$ZMX_SESSION"
        set -g _gx_env_failed ''; set -g _gx_env_ns "$gx_ns"; set -g _gx_env_session "$ZMX_SESSION"
    end
    if test -n "$_gx_env_failed"; return $gx_status; end
    set -l gx_env (env ZMX_SESSION_PREFIX= "$HOME/.local/bin/zmx" print-env "$ZMX_SESSION" 2>/dev/null)
    if test $status -ne 0
        set -g _gx_env_failed 1
        return $gx_status
    end
    for gx_line in $gx_env
        if string match -rq '^-[A-Za-z_][A-Za-z0-9_]*$' -- "$gx_line"
            set -l gx_key (string sub -s 2 -- "$gx_line")
            set -e $gx_key
        else
            set -l gx_pair (string split -m 1 '=' -- "$gx_line")
            if test (count $gx_pair) -eq 2; and string match -rq '^[A-Za-z_][A-Za-z0-9_]*$' -- "$gx_pair[1]"
                set -gx $gx_pair[1] "$gx_pair[2]"
            end
        end
    end
    return $gx_status
end
` + hookEnd + "\n", nil
	default:
		return "", errors.New("shell must be bash, zsh or fish")
	}
}

func hookPathScript(shell string) string {
	switch shell {
	case "bash":
		return `gx_rc="$HOME/.bashrc"`
	case "zsh":
		return `gx_rc="${ZDOTDIR:-$HOME}/.zshrc"`
	default:
		return `gx_rc="${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/gx-env.fish"`
	}
}

func planHook(before []byte, hook string, remove bool) ([]byte, error) {
	begin, end := bytes.Index(before, []byte(hookBegin)), bytes.Index(before, []byte(hookEnd))
	if begin < 0 && end < 0 {
		if remove {
			return before, nil
		}
		after := bytes.Clone(before)
		if len(after) > 0 && after[len(after)-1] != '\n' {
			after = append(after, '\n')
		}
		return append(after, hook...), nil
	}
	if begin < 0 || end < begin || bytes.Count(before, []byte(hookBegin)) != 1 || bytes.Count(before, []byte(hookEnd)) != 1 {
		return nil, errors.New("ambiguous gx hook markers; preserving rc file")
	}
	end += len(hookEnd)
	if end < len(before) && before[end] == '\n' {
		end++
	}
	if string(before[begin:end]) != hook {
		return nil, errors.New("gx hook was modified; preserving rc file")
	}
	if !remove {
		return before, nil
	}
	return append(bytes.Clone(before[:begin]), before[end:]...), nil
}

func (c *Companion) configureWithOptions(ctx context.Context, host string, options configureOptions) (result error) {
	if options.EnvHook && options.RemoveEnvHook {
		return errors.New("--env-hook and --remove-env-hook are mutually exclusive")
	}
	if (options.EnvHook || options.RemoveEnvHook) && options.Shell == "" {
		return errors.New("env hooks require --shell bash|zsh|fish")
	}
	if options.Shell != "" {
		if _, err := envHook(options.Shell); err != nil {
			return err
		}
	}
	installer := c.installer(host)
	if !options.DryRun {
		release, err := acquireLifecycleLock(ctx, installer)
		if err != nil {
			return err
		}
		defer func() { result = errors.Join(result, release()) }()
	}
	var hookScript string
	if options.EnvHook || options.RemoveEnvHook {
		hook, _ := envHook(options.Shell)
		probe := `set -e; if test "$(id -u)" = 0; then echo 'gx does not modify root rc files' >&2; exit 1; fi; ` + hookPathScript(options.Shell) + `; if test -L "$gx_rc" || { test -e "$gx_rc" && ! test -f "$gx_rc"; }; then echo 'rc file must be regular' >&2; exit 1; fi; printf '%s\000' "$gx_rc"; if test -f "$gx_rc"; then printf 'exists\000'; cat "$gx_rc"; else printf 'missing\000'; fi`
		out, err := installer.Output(ctx, probe)
		if err != nil {
			return err
		}
		fields := bytes.SplitN(out, []byte{0}, 3)
		if len(fields) != 3 {
			return errors.New("invalid rc inspection response")
		}
		path, before := string(fields[0]), fields[2]
		after, err := planHook(before, hook, options.RemoveEnvHook)
		if err != nil {
			return err
		}
		if !bytes.Equal(before, after) {
			if options.DryRun {
				fmt.Fprint(c.stdout, unifiedDiff(path, string(before), string(after)))
			} else {
				suffix := newMissingMarker()
				hookScript = `set -e; umask 077; ` + hookPathScript(options.Shell) + `; gx_tmp="$gx_rc.` + suffix + `.tmp"; trap 'rm -f "$gx_tmp"' EXIT; trap 'exit 1' HUP INT TERM; mkdir -p "$(dirname "$gx_rc")"; `
				if string(fields[1]) == "exists" {
					hookScript += ownershipPrelude() + `; test "$(gx_hash "$gx_rc" | cut -d ' ' -f 1)" = ` + shellQuote(wrapperDigest(string(before))) + ` || { echo 'rc file changed externally' >&2; exit 1; }; cp -p "$gx_rc" "$gx_rc.gx-backup-` + suffix + `"; cp -p "$gx_rc" "$gx_tmp"; `
				} else {
					hookScript += `test ! -e "$gx_rc" && test ! -L "$gx_rc"; `
				}
				hookScript += `printf %s ` + shellQuote(string(after)) + ` > "$gx_tmp"; mv -f "$gx_tmp" "$gx_rc"; trap - EXIT HUP INT TERM`
			}
		}
	}
	if options.DryRun {
		out, err := installer.Output(ctx, `if test -f "$HOME/.local/bin/zmx"; then cat "$HOME/.local/bin/zmx"; fi`)
		if err != nil {
			return err
		}
		if string(out) != zmxWrapper() {
			fmt.Fprint(c.stdout, unifiedDiff("~/.local/bin/zmx", string(out), zmxWrapper()))
		}
		return nil
	}
	if err := c.configure(ctx, installer); err != nil {
		return err
	}
	if strings.TrimSpace(hookScript) != "" {
		return installer.Run(ctx, hookScript)
	}
	return nil
}
