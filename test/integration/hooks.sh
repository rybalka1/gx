#!/bin/sh
# Проверяет hooks настоящими Bash, Zsh и Fish от имени обычного пользователя.
set -eu

user=alice
home=/home/$user
bin=$home/.local/bin

run_as_user() {
    su - "$user" -s /bin/sh -c "HOME=$home XDG_CONFIG_HOME=$home/.config $1"
}

write_fake_zmx() {
    mv "$bin/zmx" "$bin/zmx.real"
    cat > "$bin/zmx" <<'EOF'
#!/bin/sh
printf x >> "$HOME/gx-hook-calls"
test -z "${ZMX_SESSION_PREFIX:-}" || exit 9
case "$*" in
  *full.session*) ;;
  *) exit 8 ;;
esac
if test -f "$HOME/gx-hook-fail"; then exit 1; fi
case "$*" in
  *-s*) printf '%s\n' "export GX_TRACKED='a quoted value';" 'unset GX_REMOVED;' ;;
  *) printf '%s\n' 'GX_TRACKED=a quoted value' '-GX_REMOVED' ;;
esac
EOF
    chmod 0755 "$bin/zmx"
    chown "$user:$user" "$bin/zmx"
}

restore_zmx() {
    mv -f "$bin/zmx.real" "$bin/zmx"
}

write_bash_case() {
    cat > "$home/gx-hook-bash.sh" <<'EOF'
. "$HOME/.bashrc"
. "$HOME/.bashrc"
export ZMX_SESSION=full.session ZMX_SESSION_PREFIX=wrong GX_REMOVED=old
false
_gx_env_prompt
gx_result=$?
test "$gx_result" = 1 || exit 11
test "$GX_TRACKED" = 'a quoted value' || exit 12
test -z "${GX_REMOVED+x}" || exit 13
touch "$HOME/gx-hook-fail"
_gx_env_prompt
_gx_env_prompt
test "$(cat "$HOME/gx-hook-calls")" = xx || exit 14
ZMX_SESSION=other.full.session
_gx_env_prompt
test "$(cat "$HOME/gx-hook-calls")" = xxx || exit 15
. "$HOME/.bashrc"
_gx_env_prompt
test "$(cat "$HOME/gx-hook-calls")" = xxxx || exit 16
EOF
    chown "$user:$user" "$home/gx-hook-bash.sh"
    chmod 0700 "$home/gx-hook-bash.sh"
}

write_zsh_case() {
    cat > "$home/gx-hook-zsh.zsh" <<'EOF'
old_prompt() { test "$?" = 7 || exit 21; }
precmd_functions=(old_prompt)
source "$HOME/.zshrc"
source "$HOME/.zshrc"
test "${#precmd_functions}" = 2 || exit 22
(exit 7)
eval "${(j:;:)precmd_functions}"
export ZMX_SESSION=full.session ZMX_SESSION_PREFIX=wrong GX_REMOVED=old
false
_gx_env_prompt
gx_result=$?
test "$gx_result" = 1 || exit 11
test "$GX_TRACKED" = 'a quoted value' || exit 12
test -z "${GX_REMOVED+x}" || exit 13
touch "$HOME/gx-hook-fail"
_gx_env_prompt
_gx_env_prompt
test "$(cat "$HOME/gx-hook-calls")" = xx || exit 14
ZMX_SESSION=other.full.session
_gx_env_prompt
test "$(cat "$HOME/gx-hook-calls")" = xxx || exit 15
source "$HOME/.zshrc"
_gx_env_prompt
test "$(cat "$HOME/gx-hook-calls")" = xxxx || exit 16
EOF
    chown "$user:$user" "$home/gx-hook-zsh.zsh"
    chmod 0700 "$home/gx-hook-zsh.zsh"
}

write_fish_case() {
    cat > "$home/gx-hook-fish.fish" <<'EOF'
function old_prompt --on-event fish_prompt
    set -g gx_seen (math $gx_seen + 1)
end
source "$HOME/.config/fish/conf.d/gx-env.fish"
source "$HOME/.config/fish/conf.d/gx-env.fish"
set -g gx_seen 0
emit fish_prompt
test $gx_seen = 1; or exit 22
set -gx ZMX_SESSION full.session
set -gx ZMX_SESSION_PREFIX wrong
set -gx GX_REMOVED old
false
_gx_env_prompt
set gx_result $status
test "$gx_result" = 1; or exit 11
test "$GX_TRACKED" = 'a quoted value'; or exit 12
not set -q GX_REMOVED; or exit 13
touch "$HOME/gx-hook-fail"
_gx_env_prompt
_gx_env_prompt
test (cat "$HOME/gx-hook-calls") = xx; or exit 14
set -gx ZMX_SESSION other.full.session
_gx_env_prompt
test (cat "$HOME/gx-hook-calls") = xxx; or exit 15
source "$HOME/.config/fish/conf.d/gx-env.fish"
_gx_env_prompt
test (cat "$HOME/gx-hook-calls") = xxxx; or exit 16
EOF
    chown "$user:$user" "$home/gx-hook-fish.fish"
    chmod 0700 "$home/gx-hook-fish.fish"
}

for shell_name in bash zsh fish; do
    run_as_user "GX_OFFLINE=1 GX_NO_UPDATE_CHECK=1 gx configure --shell $shell_name --env-hook"
    case "$shell_name" in
        bash) rc=$home/.bashrc; write_bash_case; command='bash --noprofile --norc -i "$HOME/gx-hook-bash.sh"' ;;
        zsh) rc=$home/.zshrc; write_zsh_case; command='zsh -f -i "$HOME/gx-hook-zsh.zsh"' ;;
        fish) rc=$home/.config/fish/conf.d/gx-env.fish; write_fish_case; command='fish -i "$HOME/gx-hook-fish.fish"' ;;
    esac
    grep -Fq '# >>> gx env hook >>>' "$rc"
    run_as_user "GX_OFFLINE=1 GX_NO_UPDATE_CHECK=1 gx configure --shell $shell_name --env-hook"
    test "$(grep -Fc '# >>> gx env hook >>>' "$rc")" = 1
    rm -f "$home/gx-hook-calls" "$home/gx-hook-fail"
    write_fake_zmx
    if ! run_as_user "$command"; then
        restore_zmx
        exit 1
    fi
    restore_zmx
    run_as_user "GX_OFFLINE=1 GX_NO_UPDATE_CHECK=1 gx configure --shell $shell_name --remove-env-hook"
    if grep -Fq '# >>> gx env hook >>>' "$rc"; then
        echo "hook remains in $rc" >&2
        exit 1
    fi
done

printf '%s\n' 'gx Bash/Zsh/Fish hooks integration: PASS'

cat > "$home/gx-completion-fish.fish" <<'EOF'
gx completions fish | source
complete -C 'gx configure --shell ' | string match -- bash
EOF
chown "$user:$user" "$home/gx-completion-fish.fish"
run_as_user 'fish "$HOME/gx-completion-fish.fish"'
