package gx

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

const completionCommands = "attach a root install upgrade configure uninstall version list kill doctor status host cache completions help guide"

func completionScript(shell string) (string, error) {
	switch shell {
	case "bash":
		return `_gx_complete() {
    COMPREPLY=()
    local gx_item
    while IFS= read -r gx_item; do COMPREPLY+=("$gx_item"); done < <(command gx _complete "${COMP_WORDS[@]:1:COMP_CWORD}")
}
complete -F _gx_complete gx
`, nil
	case "zsh":
		return `#compdef gx
_gx_complete() {
    local -a gx_items
    gx_items=("${(@f)$(command gx _complete "${(@)words[2,CURRENT]}")}")
    (( ${#gx_items} )) && compadd -- "${gx_items[@]}"
}
compdef _gx_complete gx
`, nil
	case "fish":
		return `function _gx_complete
    set -l gx_words (commandline -opc)
    set -l gx_current (commandline -ct)
    command gx _complete $gx_words[2..-1] "$gx_current"
end
complete -c gx -f -a '(_gx_complete)'
`, nil
	default:
		return "", fmt.Errorf("shell must be bash, zsh or fish")
	}
}

func (a *App) complete(ctx context.Context, words []string) error {
	current := ""
	if len(words) > 0 {
		current = words[len(words)-1]
		words = words[:len(words)-1]
	}
	if slices.Contains(words, "--") {
		return nil
	}
	aliases := func() []string {
		entries, err := a.sshConfig.List()
		if err != nil {
			return nil
		}
		var names []string
		for _, entry := range entries {
			names = append(names, entry.Name)
		}
		return names
	}
	var candidates []string
	if len(words) == 0 {
		candidates = append(strings.Fields(completionCommands), aliases()...)
	} else {
		command := words[0]
		prev := words[len(words)-1]
		switch prev {
		case "--host":
			candidates = aliases()
		case "--shell", "completions":
			candidates = []string{"bash", "zsh", "fish"}
		case "--labels", "--hostname", "--identity", "--user", "--port", "--proxy-jump":
			return nil
		default:
			switch command {
			case "host":
				if len(words) == 1 {
					candidates = strings.Fields("add edit remove list show")
				} else if len(words) == 2 {
					candidates = aliases()
				} else {
					candidates = strings.Fields("--hostname --user --port --identity --proxy-jump --adopt --yes --dry-run")
				}
			case "cache":
				candidates = strings.Fields("prefetch path clear --keep")
			case "attach", "a", "kill":
				remote := slices.Contains(words, "--host")
				if !remote && len(words) == 1 {
					probeCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
					defer cancel()
					snapshot, err := a.companion.sessionPreflight(probeCtx, "")
					if err == nil {
						for _, name := range snapshot.Names {
							if strings.HasPrefix(name, snapshot.Prefix) {
								candidates = append(candidates, strings.TrimPrefix(name, snapshot.Prefix))
							}
						}
					}
				}
				if command != "kill" {
					candidates = append(candidates, strings.Fields("--host --labels --no-auto-install --")...)
				}
			case "root":
				candidates = append(aliases(), "--host", "--no-auto-install")
			case "configure":
				candidates = append(aliases(), strings.Fields("--shell --env-hook --remove-env-hook --dry-run")...)
			case "list":
				candidates = append(aliases(), "--short")
			case "doctor":
				candidates = append(aliases(), "--sessions")
			case "install":
				candidates = append(aliases(), "--force")
			case "upgrade", "uninstall", "version":
				candidates = aliases()
			default:
				candidates = []string{"--labels", "--no-auto-install", "--"}
			}
		}
	}
	slices.Sort(candidates)
	for _, candidate := range slices.Compact(candidates) {
		if strings.HasPrefix(candidate, current) {
			fmt.Fprintln(a.stdout, candidate)
		}
	}
	return nil
}
