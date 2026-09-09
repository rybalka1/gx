package gx

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
)

const rootSessionPrefix = "z.root."

const rootClientReadyCommand = `gx_deadline=$(($(date +%s) + 30)); until (unset ZMX_SESSION ZMX_SESSION_PREFIX; exec "$HOME/.local/bin/zmx" list) | awk -F "\\t" -v name="$ZMX_SESSION" "{ field = \$1; sub(/^[[:space:]]*/, \"\", field) } field == \"name=\" name && \$3 ~ /^clients=[1-9][0-9]*$/ { found = 1 } END { exit !found }"; do if test "$(date +%s)" -ge "$gx_deadline"; then printf '%s\n' 'root bootstrap: no attached terminal client within 30 seconds' >&2; exit 1; fi; sleep 0.05; done`

const rootShellCommand = `ZMX_HOME=${ZMX_HOME:-$HOME}; ZMX_DIR=${ZMX_DIR:-$ZMX_HOME/.local/state/zmx/run}; export ZMX_HOME ZMX_DIR; ` + rootClientReadyCommand + `; exec sudo --preserve-env=ZMX_SESSION,ZMX_HOME,ZMX_DIR -i`

func (c *Companion) Root(ctx context.Context, host string, number int) error {
	if number < 0 {
		return errors.New("root session number must be a positive integer")
	}
	preflight, err := c.sessionPreflight(ctx, host)
	if err != nil {
		return err
	}
	name := strings.TrimPrefix(nextNumberedSession(preflight.Names, preflight.Prefix+rootSessionPrefix), preflight.Prefix)
	if number > 0 {
		name = fmt.Sprintf("%s%d", rootSessionPrefix, number)
	}
	exists := slices.Contains(preflight.Names, preflight.Prefix+name)
	target := SessionTarget{Host: host, Session: name}
	if exists {
		return c.attachInteractive(ctx, target, nil)
	}
	return c.attachInteractive(ctx, target, []string{"sh", "-lc", rootShellCommand})
}

func nextRootSession(names []string, number int) (name string, exists bool) {
	sessions := make(map[string]struct{}, len(names))
	for _, existing := range names {
		sessions[existing] = struct{}{}
	}
	if number > 0 {
		name = fmt.Sprintf("%s%d", rootSessionPrefix, number)
		_, exists = sessions[name]
		return name, exists
	}
	return nextNumberedSession(names, rootSessionPrefix), false
}
