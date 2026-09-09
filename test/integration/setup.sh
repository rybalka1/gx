#!/bin/sh
# Общая подготовка одноразового Ubuntu container для Docker и GitHub Actions.
set -eu
export DEBIAN_FRONTEND=noninteractive
apt-get update
apt-get install -y --no-install-recommends ca-certificates curl expect openssh-client openssh-server sudo bash zsh fish
rm -rf /var/lib/apt/lists/*
install -d /usr/local/libexec
install -m 0755 test/integration/session.exp /usr/local/libexec/gx-session-test
install -m 0755 test/integration/root_from_user.exp /usr/local/libexec/gx-root-from-user-test
install -m 0755 test/integration/upgrade.exp /usr/local/libexec/gx-upgrade-test
install -m 0755 test/integration/features.exp /usr/local/libexec/gx-features-test
install -m 0755 test/integration/hooks.sh /usr/local/libexec/gx-hooks-test
install -m 0755 test/integration/run.sh /usr/local/bin/gx-integration-test
useradd --uid 2001 --create-home --shell /bin/bash alice
useradd --uid 2002 --create-home --shell /bin/bash bob
printf '%s\n' 'alice:gxpass' 'bob:gxpass' | chpasswd
usermod -aG sudo alice
usermod -aG sudo bob
install -d -m 0755 /run/sshd /opt/gx-test
ssh-keygen -q -t ed25519 -N '' -f /opt/gx-test/id_ed25519
for user in alice bob; do
    install -d -m 0700 -o "$user" -g "$user" "/home/$user/.ssh"
    install -m 0600 -o "$user" -g "$user" /opt/gx-test/id_ed25519.pub "/home/$user/.ssh/authorized_keys"
done
chown alice:alice /opt/gx-test/id_ed25519
chmod 0600 /opt/gx-test/id_ed25519
cat > /etc/ssh/sshd_config.d/gx-integration.conf <<'EOF'
Port 2222
ListenAddress 0.0.0.0
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
UsePAM no
AllowUsers alice bob
EOF
cat > /home/alice/.ssh/config <<'EOF'
Host alice-ssh
    HostName 127.0.0.1
    Port 2222
    User alice
    IdentityFile /opt/gx-test/id_ed25519
    StrictHostKeyChecking no
    UserKnownHostsFile /dev/null
Host bob-ssh
    HostName 127.0.0.1
    Port 2222
    User bob
    IdentityFile /opt/gx-test/id_ed25519
    StrictHostKeyChecking no
    UserKnownHostsFile /dev/null
EOF
chown alice:alice /home/alice/.ssh/config
chmod 0600 /home/alice/.ssh/config

attempts=0
until su --whitelist-environment=HTTP_PROXY,HTTPS_PROXY,NO_PROXY,http_proxy,https_proxy,no_proxy - alice -c 'GX_NO_UPDATE_CHECK=1 gx install'; do
    attempts=$((attempts + 1))
    test "$attempts" -lt 3 || exit 1
done
cp -a /home/alice/.cache/gx /opt/gx-cache

# Изолированный fixture старой версии для живого upgrade; production pin не меняется.
curl --fail --location --retry 3 https://github.com/neurosnap/zmx/releases/download/v0.7.1/zmx-0.7.1-linux-x86_64.tar.gz -o /tmp/gx-old.tar.gz
printf '%s  %s\n' ec82d753e12537b79a76bce73399d57698e529f4744eb5a1a9bcfa6fda7c4b25 /tmp/gx-old.tar.gz | sha256sum -c -
tar -xzf /tmp/gx-old.tar.gz -C /opt/gx-test zmx
printf '%s  %s\n' cd5b72a2a80bf2facb1ac74aa27f19ac2791f89ce909a4f132c4e418eb1427ec /opt/gx-test/zmx | sha256sum -c -
mv /opt/gx-test/zmx /opt/gx-test/zmx-0.7.1
