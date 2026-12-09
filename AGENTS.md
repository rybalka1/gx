---
uid: eybqdx5WJdOMEX5bJWWEY
---
# DOX framework: gx

## Назначение проекта

`gx` — персональный lifecycle/companion CLI вокруг закреплённой версии [zmx](https://github.com/neurosnap/zmx), а не замена `zmx`. Он устанавливает, настраивает, обновляет и диагностирует `zmx`, создаёт либо reattach-ит local/remote user-сессии `z.user.N` и ведёт root-сессии `z.root.N` внутри user-owned namespace.

Пользовательские примеры и полный CLI-контракт находятся в [README.md](README.md). Backend — upstream [`neurosnap/zmx`](https://github.com/neurosnap/zmx).

## Границы документации

Пользовательский CLI и его актуальная семантика находятся в [README.md](README.md). `AGENTS.md` фиксирует устойчивые архитектурные правила и workflow агента; он не хранит changelog, текущий deployment, результаты smoke-проверок или roadmap. Эти статусы ведутся в Work-карточке проекта вне repository.

## Технологии

- Go module `github.com/rybalka1/gx`, language version 1.27, только standard library.
- Pinned upstream `zmx 1.0.2`; официальные GitHub Releases assets и GitHub Releases API через `net/http`. Готовые binaries самого `gx` собирает GitHub Actions и публикует GitHub Release; их provenance не смешивается с pinned `zmx`.
- Системные OpenSSH `ssh`/`scp`, POSIX `sh`, Unix filesystem operations и portable POSIX `mkdir` locks.
- `sudo`, Linux `getent`, macOS `dscl`.
- Markdown-справка через `go:embed`.
- Go `testing`, race detector, `vet`, cross-build для Linux/macOS и Docker integration на Ubuntu 24.04 с несколькими Unix/SSH users.
- Иерархия Markdown `AGENTS.md` по [DOX](https://github.com/agent0ai/dox). DOX — checked-in guidance, а не Go dependency, runtime, configuration file или исполняемый инструмент.

Семантика DOX зафиксирована по [`agent0ai/dox` main](https://github.com/agent0ai/dox/blob/17642077b10a9e89c7052346d61e7e8cec0b6776/AGENTS.md), commit `17642077b10a9e89c7052346d61e7e8cec0b6776`.

## Глобальные продуктовые контракты

- Общая local/remote бизнес-логика проходит через `Installer`.
- Установка использует только закреплённые официальные URL, SHA256 archive и SHA256 извлечённого binary. Нельзя брать Homebrew, GitHub `latest`, runtime checksum file или произвольный локальный binary.
- Explicit remote session выполняет один `ssh -tt`; auto-named session сначала читает short list и затем запускает direct interactive `ssh -tt`.
- Fallback допустим только при случайном per-attempt marker и точном exit code `127`; он устанавливает pinned asset и повторяет operation один раз.
- OpenSSH владеет aliases, keys, ports, ProxyJump и ControlMaster. `gx` не парсит OpenSSH config для подключения и не записывает `RemoteCommand`. Значения managed fields `HostName`, `User`, `Port`, `IdentityFile` и `ProxyJump` не могут содержать Unicode control characters.
- `zmx` и sockets принадлежат обычному пользователю; root живёт внутри пользовательской zmx-сессии. Explicit `ZMX_DIR` имеет приоритет, а default строится от `ZMX_HOME`. `gx` не читает и не хранит sudo password; local process и `ssh -tt` получают terminal streams напрямую.
- Изменения управляемых SSH- и rc-файлов требуют backup. `host remove` и `--adopt` требуют `--yes` (или `--dry-run`). `host add` и `host edit` пишут после backup без `--yes`. Unmanaged SSH content, пользовательские sessions и data directories не удаляются. Lifecycle и SSH writes используют owner-token locks; подозрительные stale locks не удаляются автоматически.
- Публикация управляемых files остаётся atomic и ownership-safe; `uninstall` не удаляет заменённые пользователем binary или wrapper.
- Любое наблюдаемое изменение поведения требует regression test рядом с изменяемым package.

## Архитектура и источники истины

- `cmd/gx/main.go` — тонкая executable entry point.
- `internal/gx/app.go` — каноническое место parsing и dispatch CLI.
- `internal/gx/install.go` — lifecycle и captured/direct attach execution.
- `internal/gx/installer.go` — граница local/remote через `Installer`.
- `session.go` владеет user-session selection и общим numbered first-gap contract; `root.go` — privilege transition внутри user-owned session.
- `cache.go`, `config.go`, `extract.go`, `wrapper.go`, `sshconfig.go`, `update.go`, `help_ru.go`, `parse.go` и `runner.go` — сфокусированные компоненты с отдельными Markdown-компаньонами.

При расхождении источников executable behavior и behavioral tests определяют текущую реализацию; `README.md` определяет пользовательский контракт; корневой и дочерние `AGENTS.md` определяют workflow агента и стабильную архитектуру; одноимённые Markdown-компаньоны объясняют внутреннее устройство конкретного Go-файла. Обнаруженное противоречие исправляется в той же работе, а не сохраняется как устаревшая оговорка.

## Основной контракт

Перед изменением агент читает этот документ, затем каждый `AGENTS.md` по пути к целевому файлу и, для Go-файла, его одноимённый Markdown-компаньон. Ближайший `AGENTS.md` владеет локальными правилами; он может уточнять корневой контракт, но не ослаблять его.

Изменение source и его Markdown-компаньона — одна review unit. В той же работе обновляйте компаньон, если изменились responsibility, symbols, data flow, side effects, invariants, errors или защищаемое поведение.

## Чтение перед изменением

Перед правкой найдите и прочитайте implementation, его tests, применимый DOX-chain и связанные public/documented contracts. Для exported symbol сначала найдите все callsites средствами language server. Не создавайте вторую convention, если существующая уже задаёт тот же контракт.

## Обновление после изменения

После значимого изменения выполните documentation pass: обновите затронутый Markdown-компаньон, ближайший индекс документации файлов при добавлении/удалении/переименовании, а также `README.md` или DOX, если изменился пользовательский либо архитектурный контракт. Удаляйте устаревший текст вместо ведения дневника разработки или исторических списков.

## Стиль

Документы описывают текущее состояние, стабильные контракты, границы ownership и способ проверки. Они не пересказывают function bodies, не хранят планы реализации и не дублируют общий DOX в каждом subtree. Новый и изменяемый explanatory prose и заголовки пишутся по-русски; special terms, technology/framework names, symbols, commands, paths, environment variables, exact literals и code остаются на английском.

## Завершение работы

До завершения проверьте изменённый observable behavior целевым test или smoke command, затем выполните применимые repository checks. Убедитесь, что обновлены все callsites, tests, companion docs и индексы, а пользовательские данные не затронуты. В summary укажите точные выполненные проверки и их результат.

## Контракт документации Go-файлов

Каждый принадлежащий репозиторию Go-файл обязан иметь regular Markdown-компаньон с тем же basename: `path/name.go` → `path/name.md`. Правило включает production-файлы, `_test.go`, `documentation_test.go` и будущие generated/vendored Go-файлы. Проверка в `internal/gx/documentation_test.go` пропускает только `.git`, `.idea`, `dist` и `bin`.

Компаньон описывает текущее состояние кода, а не историю или будущие планы. Его обязательная структура:

1. `# <name>.go`;
2. `Назначение`;
3. `Реализованное поведение` либо для тестов `Защищаемые контракты`;
4. `Ключевые символы`;
5. `Входы, выходы и побочные эффекты`;
6. `Инварианты и обработка ошибок`;
7. `Зависимости`;
8. `Проверка`.

## Правила работы и проверка

Используйте небольшие сфокусированные компоненты, `Runner` для external processes и `Installer` для local/remote boundary. Не добавляйте compatibility aliases без явного продуктового решения. Не запускайте `zmx` от root и не меняйте Ghostty layout.

Стандартная немутирующая проверка из repository root:

```sh
test -z "$(gofmt -l cmd/gx/*.go internal/gx/*.go)"
go test ./...
go test -race ./...
go vet ./...
tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT
GOOS=linux GOARCH=amd64 go build -o "$tmpdir/gx-linux-amd64" ./cmd/gx
GOOS=darwin GOARCH=arm64 go build -o "$tmpdir/gx-darwin-arm64" ./cmd/gx
rm -rf "$tmpdir"
trap - EXIT
git diff --check
```

Integration behavior с real PTY, sudo и OpenSSH проверяется через `test/integration/Dockerfile` по инструкции в `test/integration/README.md`.

GitHub Actions (`.github/workflows/ci.yml`) в pull requests, на `main` и на теге собирает `gx-linux-amd64`, `gx-linux-arm64`, `gx-darwin-arm64`, `gx-darwin-amd64` и парные `.sha256` в формате `sha256sum` (хеш, два пробела, имя файла). Integration проверяет artifact этой сборки в Ubuntu 24.04; release зависит от её успеха. Тег публикует files в GitHub Release. Пользовательская установка описана в [README.md](README.md).

## Индекс дочерних DOX-документов

- [cmd/gx/AGENTS.md](cmd/gx/AGENTS.md) — executable adapter и документация `main.go`.
- [internal/gx/AGENTS.md](internal/gx/AGENTS.md) — product implementation, package tests и индекс Go-компаньонов.

Корень владеет `README.md`, `go.mod`, `.gitignore`, `.github/workflows/ci.yml`, корневой документацией и общими правилами repository. Проходные `cmd/AGENTS.md` и `internal/AGENTS.md` отсутствуют: стабильные package boundaries — `cmd/gx` и `internal/gx`.
