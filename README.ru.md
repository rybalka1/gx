# gx

[English](README.md)

gx — companion CLI вокруг закреплённой версии zmx. Он создаёт постоянные локальные и SSH-сессии пользователя, ведёт root-сессии внутри пользовательского namespace и обслуживает жизненный цикл pinned zmx.

## Привычный terminal workflow

gx задуман так, чтобы сохранить существующий terminal workflow, включая конфигурацию с Ghostty. Ghostty остаётся владельцем tabs, splits и layout; OpenSSH — владельцем параметров подключения и multiplexing; zmx — владельцем persistent processes и sockets.

gx управляет только жизненным циклом zmx и точками входа в sessions. Он сохраняет прямые terminal input/output, поэтому remote sessions и sudo prompts ведут себя как обычные terminal commands. Для SSH gx заменяет `TERM=xterm-ghostty` на `xterm-256color`, чтобы обеспечить совместимость с удалёнными hosts.

## Установка

Компилятор и исходники не нужны. Готовые бинарники `gx` публикуются в [GitHub Releases](https://github.com/rybalka1/gx/releases): [v0.1.10](https://github.com/rybalka1/gx/releases/tag/v0.1.10). Скачайте **два файла** для своего компьютера — сам binary и рядом лежащий `.sha256`.

| Компьютер | Бинарь | Файл суммы |
|-----------|--------|------------|
| Linux, обычный PC или сервер | `gx-linux-amd64` | `gx-linux-amd64.sha256` |
| Linux, ARM (например Raspberry Pi) | `gx-linux-arm64` | `gx-linux-arm64.sha256` |
| macOS, Apple Silicon | `gx-darwin-arm64` | `gx-darwin-arm64.sha256` |
| macOS, Intel | `gx-darwin-amd64` | `gx-darwin-amd64.sha256` |

Положите оба файла в одну папку, откройте в ней терминал и выполните команды. Если сумма совпала, появится строка `OK`. Если нет — файл повреждён или подменён, его нельзя ставить.

Linux:

~~~sh
sha256sum -c gx-linux-amd64.sha256
mkdir -p ~/.local/bin
chmod +x gx-linux-amd64
mv gx-linux-amd64 ~/.local/bin/gx
gx help
~~~

macOS (Apple Silicon; для Intel замените имя файла на `gx-darwin-amd64`):

~~~sh
shasum -a 256 -c gx-darwin-arm64.sha256
mkdir -p ~/.local/bin
chmod +x gx-darwin-arm64
mv gx-darwin-arm64 ~/.local/bin/gx
gx help
~~~

Файл `.sha256` выглядит так: сначала хеш, затем два пробела и **точное имя бинаря**. Команда проверки читает этот файл целиком.

~~~text
<64 hex-символа>  gx-linux-amd64
~~~

Если терминал пишет `gx: command not found`, добавьте `$HOME/.local/bin` в startup-файл своего shell и откройте новый terminal. Для Bash/Zsh используйте `export PATH="$HOME/.local/bin:$PATH"`, для Fish — `fish_add_path ~/.local/bin`. Дальше один раз поставьте pinned zmx и можно работать:

~~~sh
gx install
gx
~~~

## Актуальный CLI

~~~text
gx
gx <host> [session] [command...] [--labels "k=v ..."] [--no-auto-install]
gx attach|a [--host <ssh-host>] [session] [command...] [--labels "k=v ..."] [--no-auto-install]
gx root [--host <ssh-host>] [--no-auto-install] [number]
gx install [host] [--force]
gx upgrade|uninstall|version [host]
gx configure [host] [--shell bash|zsh|fish --env-hook|--remove-env-hook] [--dry-run]
gx list [host] [--short]
gx doctor [host] [--sessions]
gx status
gx kill <session> [host]
gx host add|edit|remove|list|show ...
gx cache prefetch|path|clear [--keep <version>]
gx completions bash|zsh|fish
gx --version|-V
gx help
gx guide|--guide [section]
~~~

## Пользовательские сессии

~~~sh
# первая свободная локальная z.user.N
gx
gx attach

# сессия с явным именем
gx attach project

# удалённая сессия: автоматическое имя или явное
gx server
gx server project
gx attach --host server project
~~~

Пустой `gx` и `gx attach` без имени сессии выбирают первый свободный `z.user.N` локально. `gx <host>` — сокращение для удалённого хоста: без имени сессии он выбирает первый свободный `z.user.N` на этом хосте.

Явная удалённая сессия идёт одним вызовом `ssh -tt`. Сессия с автоматическим именем сначала читает короткий список, затем выполняет прямой интерактивный `ssh -tt`. Для `ssh`/`scp` gx подменяет `TERM=xterm-ghostty` на `xterm-256color`: бинарник вызывается напрямую, без shell-обёртки.

Аргументы после имени сессии передаются в `zmx attach <name> [command...]`. Для встроенной команды оболочки нужен явный shell:

~~~sh
gx attach project sh -lc 'cd /srv/project && exec "$SHELL" -l'
gx attach --host server project sh -lc 'cd /srv/project && exec "$SHELL" -l'
~~~

`--` отделяет флаги gx от команды:

~~~sh
gx attach -- vim README.md
gx attach --host server -- df -h
gx server main -- tool --no-auto-install
~~~

При обычном attach labels передаются upstream отдельным полем и применяются к новой session атомарно. При reattach обновляются только переданные keys. Допустимы `key=value` с буквами, цифрами, `-`, `_` и `.`; keys `name`, `start_dir` и `cmd` зарезервированы upstream.

~~~sh
gx attach --labels "project=gx env=dev" project
gx server project --labels "env=prod" -- make deploy
~~~

Внутри уже attached user-session переход в другую session сначала создаёт отсутствующую target-session через `zmx run -d`, применяет labels и только затем переключает terminal. Ошибка labels отменяет переключение. Создание и labels при таком внутреннем переходе не атомарны: новая session может остаться без labels.

Если доверенный маркер отсутствия приходит вместе с точным кодом выхода `127`, gx устанавливает pinned zmx и повторяет операцию один раз. Ошибки аутентификации, сети и прочие сбои установку не запускают. `--no-auto-install` отключает этот запасной путь.

## Root-сессии

~~~sh
gx root
gx root 3
gx root --host server
gx root 3 --host server
gx root --host server --no-auto-install
~~~

`gx root` создаёт первый свободный `z.root.N`; явное число означает точное имя. Уже существующая сессия подключается снова, без нового sudo. Из текущей user-session gx сначала создаёт root bootstrap через public `zmx run -d`, затем переключает terminal; bootstrap ждёт client не более 30 секунд и запускает `sudo` только после подключения.

Новая root-сессия ждёт подключённого клиента, затем запускает `sudo --preserve-env=ZMX_SESSION,ZMX_HOME,ZMX_DIR -i` внутри пользовательской zmx-сессии. Локальный процесс и удалённый `ssh -tt` напрямую наследуют потоки терминала: gx не читает, не хранит и не передаёт пароль через `sudo -S`.

Не запускайте `sudo zmx attach`: так появляется отдельный namespace сокетов от имени root.

Для автоматического выбора gx читает `ZMX_SESSION_PREFIX` на целевом хосте и ищет первый свободный номер по полному имени. Например, при prefix `p.` после `p.z.user.1` выбирается `p.z.user.2`, а zmx получает логическое `z.user.2` и сам добавляет prefix. Если gx уже работает внутри сессии, этот вызов очищает `ZMX_SESSION_PREFIX` только у короткого процесса zmx, чтобы при переключении prefix не добавился второй раз. Правило общее для user/root; локальное окружение не подменяет удалённое.

## Жизненный цикл

~~~sh
gx install [host]
gx upgrade [host]
gx configure [host]
gx uninstall [host]
gx version [host]
gx list [host]
gx kill <session> [host]
gx doctor [host]
gx status
gx --version
gx -V
~~~

`gx version [host]` показывает установленный zmx. `gx --version` и `-V` показывают релиз самого gx. `gx status` — локальный snapshot: companion, pinned zmx, cache и установленный zmx.

`gx configure [host] --shell bash|zsh|fish --env-hook` добавляет managed hook только в выбранный rc-file: `.bashrc`, `${ZDOTDIR:-$HOME}/.zshrc` или `${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/gx-env.fish`. Hook запускает `print-env` внутри interactive user-session, сохраняет status предыдущей команды и после первой ошибки не делает повторных запросов для той же namespace/session. `--remove-env-hook` удаляет только неизменённый gx hook. Перед записью rc-file создаётся backup; `--dry-run` печатает diff wrapper и hook без записи.

После configure откройте новую shell или повторно подключите её rc-file. Hook использует установленный zmx: binary gx на удалённой машине не требуется. Root rc-файлы не изменяются. После ошибки запросы возобновляются при смене namespace/session или повторном подключении hook.

`gx list --short` выводит только полные имена sessions. `gx doctor --sessions` показывает фактические socket/log directories, ownership, hooks и locks; проверка `print-env` имеет общий timeout и сообщает недоступность, не предполагая версию живого daemon.

Completion scripts не меняют конфигурацию shell и не подключаются по SSH:

~~~sh
source <(gx completions bash)
source <(gx completions zsh)
gx completions fish | source
~~~

Подсказываются команды, флаги, managed SSH aliases и локальные sessions с учётом prefix. После `--` gx не подсказывает аргументы запускаемой команды. Удалённые session names вводятся вручную; TAB не запускает SSH или проверку обновлений. Для Zsh должна быть инициализирована система completion (`autoload -Uz compinit; compinit`).

gx берёт только официальный pinned-архив GitHub Releases: закреплены URL, SHA256 tarball (тот же digest, что в `*.tar.gz.sha256` рядом с релизом) и SHA256 извлечённого `zmx`. Файл checksum с GitHub во время работы не скачивается. `uninstall` удаляет только неизменённые wrapper и binary, которыми управляет gx; сессии, сокеты, журналы и файлы, которые пользователь заменил сам, сохраняются.

Обычная установка zmx — команда `gx install`. Ручная сверка ниже не нужна, чтобы пользоваться gx; это независимая проверка pinned linux/x86_64 (остальные платформы — в `internal/gx/config.go`):

~~~sh
curl -fsSL -O https://github.com/neurosnap/zmx/releases/download/v1.0.2/zmx-1.0.2-linux-x86_64.tar.gz
curl -fsSL -O https://github.com/neurosnap/zmx/releases/download/v1.0.2/zmx-1.0.2-linux-x86_64.tar.gz.sha256

# *.tar.gz.sha256 хранит digest архива; второй field — путь из сборки, его игнорируют
test "$(sha256sum zmx-1.0.2-linux-x86_64.tar.gz | awk '{print $1}')" = "$(awk '{print $1}' zmx-1.0.2-linux-x86_64.tar.gz.sha256)"
# archive digest: 2b749b04da1f09a60d08b296b0cb530408f45673bd1e26d6c004b7d96d36f4dd

tar -xzf zmx-1.0.2-linux-x86_64.tar.gz zmx
printf '%s  zmx\n' 00d12fdda6eff5874687f25c349c5d424f21138002ceaf5bf7018371b50840db | sha256sum -c -
~~~

`gx install` выполняет ту же сверку обоих digest автоматически. `zmx 1.x` требует совпадения версий client и daemon, поэтому `gx upgrade` откажется заменить binary при живых sessions. Сначала завершите sessions, затем повторите upgrade.

Wrapper использует explicit `ZMX_DIR`, иначе `$ZMX_HOME/.local/state/zmx/run` (`ZMX_HOME` по умолчанию равен user home). Для default directory применяется `ZMX_DIR_MODE`, по умолчанию `0750`; допустимы три восьмеричные цифры или четыре с начальным нулём. Некорректное значение отклоняется до изменения прав. Права explicit `ZMX_DIR` gx не меняет.

Install/configure/uninstall сериализуются блокировкой на целевом хосте. Занятая блокировка возвращает ошибку; оставшиеся locks автоматически не удаляются. `gx doctor` показывает их состояние.

## SSH-хосты

~~~sh
gx host add server --hostname 192.0.2.10 --user alice
gx host edit server --port 2222 --identity ~/.ssh/id_ed25519
gx host list
gx host show server
gx host remove server --yes
~~~

gx управляет только помеченным блоком в `~/.ssh/config`. Блок помещается перед user defaults и завершается `Host *`, поэтому managed значения сохраняют приоритет. OpenSSH по-прежнему владеет aliases, keys, ports, ProxyJump и ControlMaster; gx не записывает `RemoteCommand`. Несколько существующих `IdentityFile` сохраняются в исходном порядке при edit/adopt; явный `--identity` заменяет список одним key.

Managed alias должен быть буквальным именем, без wildcard patterns. Поля: `--hostname`, `--user`, `--port`, `--identity`, `--proxy-jump`; путь с пробелами заключайте в кавычки. Для переноса существующего литерального Host используйте `--adopt --yes`. Add/edit создают backup перед записью; remove и adopt требуют `--yes` либо `--dry-run`. Dry-run показывает изменения без записи. Запись проходит под локальной блокировкой и отклоняется, если файл изменился извне до публикации; неоднозначный перенос блока также завершается ошибкой.

## Кэш и guide

~~~sh
gx cache path
gx cache prefetch
gx cache clear [--keep 1.0.2]
gx guide
gx guide ssh
gx --guide команды
~~~

`GX_OFFLINE=1` разрешает попадание в уже проверенный кэш и отклоняет промах без HTTP. Русский guide соответствует pinned zmx 1.0.2.

Changelog, текущий deployment, результаты smoke-проверок и открытые пункты ведутся в Work-карточке проекта вне repository.

## Участие

Сообщайте об ошибках через Issues существующего проекта и предлагайте изменения через Merge Requests. Для изменения наблюдаемого поведения добавьте regression test и обновите связанную документацию.

## Лицензия

Проект распространяется по [MIT License](LICENSE).
