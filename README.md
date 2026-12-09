# gx

[Русская версия](README.ru.md)

`gx` is a companion CLI for the pinned `zmx` release. It creates persistent local and SSH user sessions, manages root sessions inside the user namespace, and installs and diagnoses the pinned `zmx` client.

## Terminal-first workflow

gx is designed to preserve an existing terminal workflow, including a Ghostty-based setup. Ghostty remains responsible for tabs, splits, and layout; OpenSSH remains responsible for connection settings and multiplexing; zmx owns persistent processes and sockets.

gx manages only the zmx lifecycle and session entry points. It keeps terminal input and output direct, so remote sessions and sudo prompts behave like ordinary terminal commands. For SSH connections, gx maps `TERM=xterm-ghostty` to `xterm-256color` for compatibility with remote hosts.

## Install

Prebuilt binaries and SHA256 files are published in [GitHub Releases](https://github.com/rybalka1/gx/releases). Download both the binary for your platform and its adjacent `.sha256` file.

| Platform | Binary |
| --- | --- |
| Linux amd64 | `gx-linux-amd64` |
| Linux arm64 | `gx-linux-arm64` |
| macOS Apple Silicon | `gx-darwin-arm64` |
| macOS Intel | `gx-darwin-amd64` |

Linux:

```sh
sha256sum -c gx-linux-amd64.sha256
mkdir -p ~/.local/bin
chmod +x gx-linux-amd64
mv gx-linux-amd64 ~/.local/bin/gx
```

macOS (replace the filename for Intel Macs):

```sh
shasum -a 256 -c gx-darwin-arm64.sha256
mkdir -p ~/.local/bin
chmod +x gx-darwin-arm64
mv gx-darwin-arm64 ~/.local/bin/gx
```

Add `~/.local/bin` to `PATH` if needed, then run:

```sh
gx install
gx
```

## Commands

```text
gx
gx <host> [session] [command...] [--labels "k=v ..."] [--no-auto-install]
gx attach|a [--host <ssh-host>] [session] [command...] [--labels "k=v ..."] [--no-auto-install]
gx root [--host <ssh-host>] [--no-auto-install] [number]
gx install|upgrade|uninstall|version [host]
gx configure [host] [--shell bash|zsh|fish --env-hook|--remove-env-hook] [--dry-run]
gx list [host] [--short]
gx doctor [host] [--sessions]
gx host add|edit|remove|list|show ...
gx cache prefetch|path|clear [--keep <version>]
gx completions bash|zsh|fish
gx help
```

`gx` and `gx attach` select the first free local `z.user.N` session. `gx <host>` is the remote shorthand. Use `--` before a command whose arguments may look like gx flags.

```sh
gx attach project
gx server project
gx attach -- vim README.md
gx attach --labels "project=gx env=dev" project
gx root --host server
```

`gx root` creates or reattaches `z.root.N` without running `zmx` as root. Shell environment hooks are opt-in through `gx configure --shell bash|zsh|fish --env-hook`.

```sh
source <(gx completions bash)
source <(gx completions zsh)
gx completions fish | source
```

Managed SSH hosts are stored in the marked part of `~/.ssh/config`:

```sh
gx host add server --hostname 192.0.2.10 --user alice
gx host edit server --port 2222 --identity ~/.ssh/id_ed25519
gx host remove server --yes
```

`gx` verifies the pinned official zmx archive and extracted binary before installation. It preserves user-modified managed files, sessions, sockets, logs, and data directories. `zmx 1.x` requires the client and daemon to be the same version, so `gx upgrade` refuses to replace the binary while live sessions exist. Close those sessions, then run the upgrade again.

## Contributing

Report problems through GitHub Issues and propose changes through pull requests. Changes to observable behavior should include a regression test and matching documentation.

## License

[MIT License](LICENSE)
