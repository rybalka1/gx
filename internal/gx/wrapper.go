package gx

import "strings"

const (
	wrapperMarker         = "# gx-zmx-wrapper-v3"
	legacyWrapperMarkerV2 = "# gx-zmx-wrapper-v2"
)

func legacyWrapperV3() string {
	return strings.Join([]string{
		"#!/bin/sh",
		wrapperMarker,
		`ZMX_SOURCE=$0`,
		`while test -h "$ZMX_SOURCE"; do`,
		`    ZMX_LINK=$(readlink "$ZMX_SOURCE") || exit 1`,
		`    case "$ZMX_LINK" in`,
		`        /*) ZMX_SOURCE=$ZMX_LINK ;;`,
		`        *) ZMX_SOURCE=$(cd -P "$(dirname "$ZMX_SOURCE")" && pwd)/$ZMX_LINK ;;`,
		`    esac`,
		`done`,
		`ZMX_ROOT=$(cd -P "$(dirname "$ZMX_SOURCE")" && pwd) || exit 1`,
		`if test -z "${ZMX_DIR:-}"; then`,
		`    if test -z "${ZMX_HOME:-}"; then`,
		`        if test "$(id -u)" = 0 && test -n "${SUDO_USER:-}"; then`,
		`            if command -v getent >/dev/null 2>&1; then`,
		`                ZMX_HOME=$(getent passwd "$SUDO_USER" 2>/dev/null | while IFS=: read -r _ _ _ _ _ home _; do printf '%s\n' "$home"; break; done)`,
		`            fi`,
		`            if test -z "${ZMX_HOME:-}" && command -v dscl >/dev/null 2>&1; then`,
		`                ZMX_DSCL=$(dscl . -read "/Users/$SUDO_USER" NFSHomeDirectory 2>/dev/null || :)`,
		`                case "$ZMX_DSCL" in`,
		`                    "NFSHomeDirectory: "*) ZMX_HOME=${ZMX_DSCL#NFSHomeDirectory: } ;;`,
		`                esac`,
		`            fi`,
		`            if test -z "${ZMX_HOME:-}"; then`,
		`                printf '%s\n' "zmx wrapper: cannot resolve home for SUDO_USER=$SUDO_USER; set ZMX_HOME" >&2`,
		`                exit 1`,
		`            fi`,
		`        else`,
		`            ZMX_HOME=$HOME`,
		`        fi`,
		`    fi`,
		`    export ZMX_HOME`,
		`    ZMX_DIR="$ZMX_HOME/.local/state/zmx/run"`,
		`    export ZMX_DIR`,
		`    mkdir -p "$ZMX_DIR" && chmod 0750 "$ZMX_DIR" || exit`,
		`else`,
		`    export ZMX_DIR`,
		`    mkdir -p "$ZMX_DIR" || exit`,
		`fi`,
		`exec "$ZMX_ROOT/zmx.bin" "$@"`,
	}, "\n") + "\n"
}

func zmxWrapper() string {
	return strings.Replace(legacyWrapperV3(), `    mkdir -p "$ZMX_DIR" && chmod 0750 "$ZMX_DIR" || exit`, `    ZMX_MODE=${ZMX_DIR_MODE:-0750}
    case "$ZMX_MODE" in
        [0-7][0-7][0-7]|0[0-7][0-7][0-7]) ;;
        *) printf '%s\n' 'invalid ZMX_DIR_MODE: expected octal permissions' >&2; exit 1 ;;
    esac
    mkdir -p "$ZMX_DIR" && chmod "$ZMX_MODE" "$ZMX_DIR" || exit`, 1)
}

func legacyWrapperV2() string {
	return `#!/bin/sh
# gx-zmx-wrapper-v2
if test -z "${ZMX_DIR:-}"; then
    ZMX_DIR="$HOME/.local/state/zmx/run"
    export ZMX_DIR
    mkdir -p "$ZMX_DIR" && chmod 0750 "$ZMX_DIR" || exit
else
    export ZMX_DIR
    mkdir -p "$ZMX_DIR" || exit
fi
exec "$HOME/.local/bin/zmx.bin" "$@"
`
}
