---
uid: UfIKKomoCOMCc9W9vPnzF
title: 'zmx_help_ru'
---
# zmx: русская справка

Перевод актуален для `zmx 1.0.2`, закреплённого в этой версии `gx`. Установка самого `gx` без компилятора описана в `README.md` репозитория.

Источники: официальный сайт <https://zmx.sh/>, [changelog v1.0.2](https://github.com/neurosnap/zmx/blob/v1.0.2/CHANGELOG.md) и вывод `zmx 1.0.2 help`. Если сайт и бинарник расходятся, синтаксис установленного бинарника считается приоритетным.

`zmx` сохраняет терминальные процессы и позволяет отключаться от shell-сессии, не завершая ее. После повторного подключения восстанавливаются экран, позиция курсора и история вывода. Окна, вкладки и панели остаются задачей терминального эмулятора или оконного менеджера.

## Возможности

- Сохранение shell-сессии после закрытия терминала или обрыва SSH.
- Повторное подключение с восстановлением состояния терминала.
- Несколько клиентов в одной сессии.
- Нативный scrollback терминала.
- Запуск и отправка команд без attach.
- Чтение истории и наблюдение за выводом.
- Работа на Linux и macOS.
- `zmx` не предоставляет окна, вкладки и split-панели как `tmux`.

## Команды zmx

```text
zmx attach [--labels "k=v ..."] <name> [command...]  Подключиться или создать сессию
zmx run <name> [-d] [command...]                       Выполнить команду без attach
zmx send <name> <text...>                              Отправить байты во вход PTY
zmx print <name> <text...>                             Добавить текст на экран сессии
zmx write <name> <file_path>                           Записать stdin в файл через сессию
zmx detach                                             Отключить всех клиентов
zmx list|ls [--short]                                  Показать активные сессии
zmx get <name>                                         Получить labels сессии
zmx set <name> k=v ...                                 Установить labels; k= удаляет label
zmx clear <name>                                       Удалить все labels сессии
zmx print-env [-s] <name> [key]                        Вывести tracked environment лидера
zmx kill <name>... [--force]                           Завершить сессии и клиентов
zmx history <name> [--vt|--html] [--screen|--scrollback N]  Вывести scrollback
zmx wait <name>...                                      Дождаться detached-задач
zmx tail <name>...                                      Следить за выводом
zmx completions <shell>                                 Создать completion для shell
zmx version                                Версия, socket_dir и log_dir
zmx help                                   Оригинальная английская справка
```

Сокращения из upstream help выделены квадратными скобками: например, `zmx a` означает `zmx attach`, `zmx l` означает `zmx list`, а `zmx hi` означает `zmx history`.

## Подключение и отключение

Создать сессию или подключиться к существующей:

```sh
zmx attach dev
```

Новая сессия запускает login shell из `$SHELL` внутри PTY. Вместо shell можно сразу передать команду:

```sh
zmx attach dev vim
```

Labels можно задать атомарно при создании сессии: если процесс прервется, отдельная сессия без labels не останется.

```sh
zmx attach --labels "project=api role=worker" build
```

Рекомендуемый способ отключения — закрыть окно или вкладку терминала. Также можно нажать `Ctrl+\` для текущего клиента или выполнить:

```sh
zmx detach
```

Если `Ctrl+\` нужен другой программе, например `vim` в режиме `:terminal`, задайте `ZMX_NO_DETACH_KEY=1` и отключайтесь командой или закрытием окна.

Повторное подключение:

```sh
zmx attach dev
```

Завершить сессию:

```sh
zmx kill dev
zmx kill dev --force
```

Не запускайте пользовательскую сессию через `sudo zmx`: root получит отдельные сокеты и ownership. Откройте обычную сессию и выполните `sudo -i` внутри нее.

## Запуск команд

`run` передает команду в PTY сессии. Команды выполняются последовательно; не отправляйте несколько `run` параллельно в одну сессию. Аргументы передаются как есть, поэтому всю команду не нужно заключать в дополнительные кавычки.

```sh
zmx run dev ls
zmx run dev zig build
zmx run dev grep -r TODO src
zmx run dev git log --oneline
echo "данные" | zmx run dev cat
```

stdin по умолчанию направлен из `/dev/null`, чтобы pager, editor или prompt не заблокировал задачу. Для интерактивного ввода используйте `send`.

Detached-задача:

```sh
zmx run dev -d sleep 10
zmx wait dev
```

`wait` принимает несколько имен сессий:

```sh
zmx wait dev other
```

## Ввод и вывод

`send` отправляет байты непосредственно во вход PTY и не добавляет Enter автоматически. Для выполнения команды добавьте carriage return `\r`:

```sh
printf 'ls -la\r' | zmx send dev
printf 'echo hello\r' | zmx send dev
zmx send dev "$(printf '\x03')"
```

`send` не создает completion marker и не отслеживает exit code. Он подходит для TUI, интерактивных prompts и программ, читающих stdin.

`print` добавляет текст только на экран и в scrollback. Shell не получает эти данные:

```sh
printf '\r\nhello\r\n' | zmx print dev
zmx print dev "$(printf '\r\nalert\r\n')"
```

`write` передает stdin в файл внутри сессии и работает через SSH:

```sh
echo "hello" | zmx write dev /tmp/hello.txt
cat main.zig | zmx write dev src/main.zig
```

Путь может быть абсолютным или относительным к текущему каталогу shell. В remote-окружении требуются `base64` и `printf`; большие файлы делятся на части примерно по 48 KiB. Одинарные кавычки в пути не поддерживаются.

## История и наблюдение

Вывести scrollback:

```sh
zmx history dev
zmx history dev | tail -100
```

Сохранить terminal-разметку или HTML:

```sh
zmx history dev --vt
zmx history dev --html
```

`zmx 1.0.2` может выводить только активный экран или ограниченное число строк scrollback, что удобно для polling:

```sh
zmx history dev --screen
zmx history dev --scrollback 512
```

Следить за новым выводом:

```sh
zmx tail dev
```

Показать список сессий:

```sh
zmx list
zmx ls --short
zmx list | grep project=zmx
```

В полном списке `zmx 1.0.2` показывает текущий `cwd`, который обновляется через OSC 7 от подключившегося клиента. Для фильтрации labels используйте обычный `grep`.

## Labels

Labels — пары `key=value`, живущие в памяти только до завершения сессии. Они предназначены для поиска и фильтрации. Для новой сессии используйте atomic `zmx attach --labels`; для уже работающей — `set`.

```sh
zmx set dev project=zmx env=dev
zmx get dev
zmx get dev project
zmx list | grep project=zmx
zmx clear dev
```

Удалить отдельный label:

```sh
zmx set dev project=
```

Точка означает текущую сессию:

```sh
zmx set . status=fail
```

## Переменные окружения

```text
SHELL                 Shell для новых сессий
ZMX_DIR               Каталог сокетов, приоритет 1
XDG_RUNTIME_DIR       Основа каталога сокетов, приоритет 2
TMPDIR                Основа каталога сокетов, приоритет 3
ZMX_SESSION           Имя текущей сессии, задается автоматически
ZMX_SESSION_PREFIX    Префикс для всех имен сессий
ZMX_TRACK_ENV         Список отслеживаемых переменных клиентов через запятую
ZMX_DIR_MODE          Права socket/log directories, по умолчанию 0750
ZMX_LOG_MODE          Права log files, по умолчанию 0640
ZMX_NO_DETACH_KEY     Отключить сочетание Ctrl+\ для detach
```

Wrapper, установленный `gx`, задает стабильный `ZMX_DIR=$HOME/.local/state/zmx/run`, если пользователь не указал свое значение. Это позволяет SSH и локальному терминалу видеть одинаковые сессии.

## Обновление окружения клиентов

При повторном attach значения, описывающие клиентское подключение (`SSH_AUTH_SOCK`, `DISPLAY`, terminal remote-control variables), могут устареть в уже работающей shell. `zmx 1.0.2` хранит environment лидирующего клиента; `print-env` выводит все переменные в формате `KEY=VALUE` или одну конкретную, а `-s` — POSIX-команды `export`/`unset`.

```sh
zmx print-env .
zmx print-env dev SSH_AUTH_SOCK
eval "$(zmx print-env -s .)"
```

Для Bash, Zsh и Fish gx умеет поставить такой hook явно, без изменения root rc-files:

```sh
gx configure --shell bash --env-hook
gx configure --shell zsh --env-hook
gx configure --shell fish --env-hook
gx configure --shell zsh --remove-env-hook
```

Hook запускается только в interactive user-session, сохраняет exit status предыдущей команды и после первой ошибки не повторяет запрос для той же namespace/session. Bash/Zsh используют `print-env -s`; Fish разбирает обычный формат. `gx configure ... --dry-run` показывает изменения без записи, а включение создаёт backup выбранного rc-file.

По умолчанию отслеживаются `DISPLAY`, `SSH_AUTH_SOCK`, `SSH_AGENT_PID`, `SSH_CONNECTION`, `WINDOWID`, `XAUTHORITY`, `KITTY_LISTEN_ON`, `KITTY_PID` и `KITTY_WINDOW_ID`. Список можно заменить, например `export ZMX_TRACK_ENV="DISPLAY,SSH_AUTH_SOCK,GPG_AGENT_INFO"`.

## Префикс сессий

`ZMX_SESSION_PREFIX` добавляется ко всем именам сессий:

```sh
export ZMX_SESSION_PREFIX="d."
zmx attach runner  # итоговое имя d.runner
zmx attach tests   # итоговое имя d.tests
zmx kill tests     # завершает d.tests
```

`gx` не настраивает и не выводит `ZMX_SESSION_PREFIX` из имени host. В частности, `gx d.runner` — это remote shorthand для SSH Host `d.runner`; для literal remote session используйте, например, `gx d.runner main` либо `gx attach --host d.runner main`.

## Вложенные сессии

Вложенные сессии не поддерживаются. Внутри session `ZMX_SESSION` уже задан; вызов `zmx attach other` переключит вызывающий terminal на `other`, а не создаст вложенный client. Если script, build tool или agent должен attach-иться самостоятельно, очистите унаследованную переменную:

```sh
env -u ZMX_SESSION zmx attach other
```

Для неинтерактивной работы используйте `zmx run`: он не переключает terminal вызывающего клиента.

## Работа через SSH

Для ручного подключения нужен PTY:

```sh
ssh -t dev-box zmx attach default
```

Без `-t` удаленный shell не получает терминал, поэтому отображение может работать неправильно.

Локальная user-сессия с автоматическим именем `z.user.N`:

```sh
gx
gx attach
```

Remote auto session и explicit session:

```sh
gx dev-box
gx dev-box default
gx attach --host dev-box editor vim /srv/project/README.md
```

Без имени `gx` читает short session list и выбирает первый свободный `z.user.N`. Named `attach` локален без `--host`; shorthand `gx <host>` остаётся remote. Explicit имя передаётся буквально.

Аргументы после имени session передаются в `zmx attach <name> [command...]`. `cd` является shell builtin, поэтому для смены каталога нужен явный shell:

```sh
gx attach project sh -lc 'cd /srv/project && exec "$SHELL" -l'
gx attach --host dev-box project sh -lc 'cd /srv/project && exec "$SHELL" -l'
```

Labels передаются upstream отдельным `--labels` field. При обычном attach новая session получает их атомарно; при reattach обновляются только переданные keys. В уже attached user-session gx создаёт отсутствующую target через `zmx run -d`, применяет labels через `zmx set` и только затем переключает terminal, поэтому ошибка labels не переключает terminal. Создание и labels в этом двухшаговом пути не атомарны: при ошибке может остаться новая session без labels.

```sh
gx attach --labels "project=gx env=dev" project
gx dev-box project --labels "env=prod" -- make deploy
```

После завершения переданной команды завершается и сессия. Без команды zmx запускает обычный login shell.

Explicit remote session выполняет один `ssh -tt` без platform/version/bootstrap probes. Auto-named remote session сначала читает short list, затем запускает interactive `ssh -tt`. Если zmx отсутствует, gx распознает служебный marker, установит pinned-версию из cache и повторит operation один раз. Отключить fallback:

```sh
gx dev-box default --no-auto-install
gx attach --host dev-box default --no-auto-install
```

Для однозначного отделения gx flags и команды используйте `--`. Это также позволяет запустить command с автоматически выбранной session:

```sh
gx dev-box default --no-auto-install -- tool --no-auto-install
gx attach -- vim README.md
gx attach --host dev-box -- df -h
gx dev-box -- sudo -i
```

`gx` использует системный OpenSSH config, поэтому продолжают работать `IdentityFile`, `Port`, `ProxyJump`, `ControlMaster`, agent и `known_hosts`.

Алиасы Host для `gx <host>` можно завести через `gx host` — это пишет только блок `# >>> gx managed >>>` в `~/.ssh/config` и **не** добавляет `RemoteCommand`:

```sh
gx host add server --hostname 192.0.2.10 --user alice
gx host list
gx host show server
gx host edit server --port 2222
gx host remove server --yes
```

Дополнительно: `--identity`, `--proxy-jump`, `--dry-run`, `--adopt --yes` (перенос существующего литерального Host в managed block). Перед записью создается backup. Обычный `ssh server` остается обычным shell.

## Каталог сокетов

Каждая сессия получает Unix socket. Upstream zmx выбирает каталог в таком порядке:

1. `ZMX_DIR` — точный путь.
2. `XDG_RUNTIME_DIR/zmx` — рекомендуемый Linux-вариант.
3. `TMPDIR/zmx-<uid>`.
4. `/tmp/zmx-<uid>`.

Разные значения `XDG_RUNTIME_DIR` или macOS `TMPDIR` могут разделить SSH и локальные сессии. Поэтому wrapper `gx` использует единый каталог в home directory.

У wrapper gx приоритет имеет explicit `ZMX_DIR`, иначе используется `$ZMX_HOME/.local/state/zmx/run`, где `ZMX_HOME` по умолчанию равен user home. Права default directory задаёт `ZMX_DIR_MODE` (по умолчанию `0750`): три восьмеричные цифры или четыре с начальным нулём. Ошибка значения отклоняется до chmod. Права explicit `ZMX_DIR` gx не меняет.

## Права и логи

По умолчанию socket и log directories имеют mode `0750`, log files — `0640`. Для общего group-доступа можно настроить:

```sh
export ZMX_DIR_MODE=0770
export ZMX_LOG_MODE=0660
```

Глобальный log хранится в `log_dir/zmx.log`, session logs — в `log_dir/<session>.log`. `zmx version` показывает фактические `socket_dir` и `log_dir`.

## Shell prompt

Внутри сессии доступна переменная `ZMX_SESSION`. Минимальный индикатор для bash/zsh:

```sh
if [[ -n $ZMX_SESSION ]]; then
  export PS1="[$ZMX_SESSION] ${PS1}"
fi
```

Для fish:

```fish
if set -q ZMX_SESSION
  echo -n "[$ZMX_SESSION] "
end
```

Для powerlevel10k, Starship и oh-my-posh используйте их штатные custom/env segments. Полные примеры опубликованы на <https://zmx.sh/>.

## Автодополнение

Bash:

```sh
eval "$(zmx completions bash)"
```

Zsh:

```sh
eval "$(zmx completions zsh)"
```

Fish:

```fish
zmx completions fish | source
```

Также поддерживаются Nushell (`nu`) и Yash (`yash`). При установке через Homebrew completions настраиваются формулой, но `gx` устанавливает только pinned официальный binary и не использует Homebrew.

Completion gx выводится отдельно и не меняет shell configuration. Во время TAB он использует local data, не запускает SSH и update check:

```sh
source <(gx completions bash)
source <(gx completions zsh)
gx completions fish | source
```

## Известные ограничения

- `zmx 1.x` требует совпадения версий client и daemon. `gx upgrade` откажется заменить binary, пока есть live sessions; завершите их и повторите upgrade.
- Вложенные сессии не поддерживаются: унаследованный `ZMX_SESSION` меняет семантику `attach`; используйте `env -u ZMX_SESSION` или `zmx run`.
- После восстановления kitty keyboard mode некоторые программы, например `psql`, могут отображать escape sequences.
- `zmx` не заменяет window manager, tabs, splits и layouts `tmux`.

## Быстрая памятка

```sh
zmx attach main                    # создать или подключиться
zmx list                           # список сессий
zmx detach                         # отключить клиентов
zmx history main | tail -100       # последние строки истории
zmx tail main                      # следить за выводом
zmx run main git status            # выполнить команду
printf 'yes\r' | zmx send main     # отправить интерактивный ввод
zmx kill main --force              # завершить сессию
```

## Команды gx

```text
gx
gx <host> [session] [command...] [--labels "k=v ..."] [--no-auto-install]
gx attach|a [--host HOST] [session] [--labels "k=v ..."] [-- command...]
gx root [--host HOST] [N] [--no-auto-install]
gx install [host] [--force]
gx upgrade|uninstall|version [host]
gx configure [host] [--shell bash|zsh|fish --env-hook|--remove-env-hook] [--dry-run]
gx list [host] [--short]
gx doctor [host] [--sessions]
gx kill <session> [host]
gx host add|edit|remove|list|show ...
gx cache prefetch|path|clear [--keep VERSION]
gx completions bash|zsh|fish
gx status
gx --version|-V
gx help
gx guide|--guide [section]
```

`gx version` показывает установленный zmx, `gx --version` — версию gx. `gx install` устанавливает pinned asset, `upgrade` заменяет binary, `configure` обновляет управляемый wrapper и явно выбранный hook. `uninstall` сохраняет изменённые пользователем файлы, sessions и data directories. `status` показывает локальный snapshot. `GX_OFFLINE=1` разрешает только verified cache, `GX_NO_UPDATE_CHECK=1` отключает проверку новых версий.

## Root-сессии gx

```sh
gx root
gx root 3
gx root --host server
gx root --host server 3
```

Без номера выбирается первый свободный `z.root.N`; существующая session подключается без нового sudo. Из user-session gx создаёт bootstrap через `zmx run -d`, переключает terminal и ждёт attached client до 30 секунд. Только затем выполняется `sudo --preserve-env=ZMX_SESSION,ZMX_HOME,ZMX_DIR -i`. Отмена sudo завершает bootstrap. Пароль читается sudo через терминал, sockets принадлежат обычному пользователю. Root rc-файлы hooks не меняют.

Для user/root auto naming gx читает `ZMX_SESSION_PREFIX` на целевом хосте. При prefix `p.` и существующей `p.z.user.1` следующая session — `p.z.user.2`; zmx получает логическое `z.user.2` и сам добавляет prefix. Если gx уже работает внутри сессии, этот вызов очищает `ZMX_SESSION_PREFIX` только у короткого процесса zmx, чтобы при переключении prefix не добавился второй раз. Локальный prefix не подменяет удалённый. `gx root 3` с этим prefix означает `p.z.root.3`.

## Диагностика gx

```sh
gx list --short
gx list server --short
gx doctor
gx doctor server --sessions
```

`list --short` выводит полные имена без форматирования. Doctor показывает socket/log directories, ownership, lifecycle/SSH-config locks и целостность hooks. Наличие hook в файле не означает его активацию в текущей shell. `--sessions` дополнительно проверяет `print-env` с общим трёхсекундным бюджетом; отмена процесса имеет небольшие накладные расходы. Timeout обозначает недоступную возможность, а не доказанную версию daemon.
