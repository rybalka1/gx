#!/bin/sh
set -eu

export GX_NO_UPDATE_CHECK=1
test_password=gxpass

/usr/sbin/sshd

seed_cache() {
    user=$1
    install -d -m 0755 -o "$user" -g "$user" "/home/$user/.cache"
    cp -a /opt/gx-cache "/home/$user/.cache/gx"
    chown -R "$user:$user" "/home/$user/.cache/gx"
}

run_session() {
    /usr/local/libexec/gx-session-test "$@"
}

run_root_from_user() {
    /usr/local/libexec/gx-root-from-user-test "$@"
}

assert_session() {
    user=$1
    session=$2
    if ! su - "$user" -c 'GX_NO_UPDATE_CHECK=1 "$HOME/.local/bin/zmx" list --short' | grep -Fx "$session" >/dev/null; then
        echo "missing session $session for $user" >&2
        exit 1
    fi
}

assert_user_owned_namespace() {
    user=$1
    run_dir="/home/$user/.local/state/zmx/run"
    if find "$run_dir" -mindepth 1 -maxdepth 1 ! -user "$user" -print -quit | grep . >/dev/null; then
        echo "non-$user-owned entry found in $run_dir" >&2
        exit 1
    fi
}

for user in alice bob; do
    seed_cache "$user"
done

# Отсутствующий zmx должен устанавливаться самим attach из verified offline cache.
su - alice -c 'GX_NO_UPDATE_CHECK=1 gx uninstall'
run_session alice "$test_password" 2002 auto.remote 0 'gx bob-ssh auto.remote'
run_session alice "$test_password" 2001 z.user.1 0 'gx'
run_session alice "$test_password" 2001 z.user.2 0 'gx attach'
run_session alice "$test_password" 2001 project 0 'gx attach project'
run_session bob "$test_password" 2002 z.user.1 0 'gx attach'

assert_session alice z.user.1
assert_session alice z.user.2
assert_session alice project
assert_session bob z.user.1

su - alice -c 'ssh alice-ssh true'
su - alice -c 'ssh bob-ssh true'

run_session alice "$test_password" 2001 z.user.3 0 'gx alice-ssh'
run_session alice "$test_password" 2002 z.user.2 0 'gx attach --host bob-ssh'
run_session alice "$test_password" 2001 remote.project 0 'gx attach --host alice-ssh remote.project'

assert_session alice z.user.3
assert_session alice remote.project
assert_session bob z.user.2

su - alice -c 'sudo -K'
su - bob -c 'sudo -K'
run_session alice "$test_password" 0 z.root.1 1 'gx root'
run_session bob "$test_password" 0 z.root.1 1 'gx root'

su - alice -c 'ssh alice-ssh sudo -K'
run_session alice "$test_password" 0 z.root.2 1 'gx root --host alice-ssh'
su - alice -c 'ssh bob-ssh sudo -K'
run_session alice "$test_password" 0 z.root.2 1 'gx root --host bob-ssh'

su - alice -c 'sudo -K'
run_root_from_user alice "$test_password" z.user.1 z.root.3
su - alice -c 'sudo -K'
run_session alice "$test_password" 0 z.root.3 0 'gx root 3'

assert_session alice z.root.1
assert_session alice z.root.2
assert_session alice z.root.3
assert_session bob z.root.1
assert_session bob z.root.2

run_session alice "$test_password" 2001 local.z.user.1 0 'ZMX_SESSION_PREFIX=local. gx'
run_session alice "$test_password" 2001 local.z.user.2 0 'ZMX_SESSION_PREFIX=local. gx'
su - alice -c 'sudo -K'
run_root_from_user alice "$test_password" z.user.1 local.z.root.1 'ZMX_SESSION_PREFIX=local. gx attach z.user.1'
su - alice -c 'sudo -K'
run_session alice "$test_password" 0 local.z.root.1 0 'ZMX_SESSION_PREFIX=local. gx root 1'
cp /home/bob/.profile /tmp/gx-bob-profile
printf '\nexport ZMX_SESSION_PREFIX=remote.\n' >> /home/bob/.profile
run_session alice "$test_password" 2002 remote.z.user.1 0 'ZMX_SESSION_PREFIX=wrong. gx bob-ssh'
su - bob -c 'sudo -K'
run_root_from_user alice "$test_password" z.user.1 remote.z.root.1 'gx attach --host bob-ssh z.user.1'
su - bob -c 'sudo -K'
run_session alice "$test_password" 0 remote.z.root.1 0 'ZMX_SESSION_PREFIX=wrong. gx root --host bob-ssh 1'
cat /tmp/gx-bob-profile > /home/bob/.profile

assert_user_owned_namespace alice
assert_user_owned_namespace bob
/usr/local/libexec/gx-features-test
/usr/local/libexec/gx-upgrade-test
/usr/local/libexec/gx-hooks-test

echo 'gx Ubuntu local/SSH multi-user integration: PASS'
