# DOX framework: internal/gx

## Назначение

`internal/gx` владеет продуктовой реализацией `gx`: CLI dispatch, lifecycle pinned `zmx`, installers, cache, archive extraction, wrapper, root/session behavior, SSH config, update checks, embedded guide, utilities и package tests.

## Зона ответственности

- `app.go` собирает зависимости, разбирает CLI и запускает interactive fallback/notices.
- `install.go` оркестрирует lifecycle commands, captured explicit attach и direct interactive attach.
- `installer.go` задаёт boundary `Installer` для local/remote execution.
- `cache.go`, `config.go` и `extract.go` получают pinned assets и сверяют SHA256 archive и извлечённого `zmx` против значений из `Asset`, а не против самоподписанного `verified.json`.
- `session.go` выбирает local/remote `z.user.N` с target prefix; `root.go` ведёт `z.root.N`; вместе с `wrapper.go` они сохраняют user-owned `ZMX_DIR`.
- `hooks.go` ведёт opt-in Bash/Zsh/Fish environment hooks, `completion.go` генерирует completion scripts, `doctor.go` дополняет диагностику runtime state.
- `sshconfig.go` редактирует только managed SSH block и отклоняет control characters в whitelisted fields; `update.go` ведёт notices; `help_ru.go` читает embedded guide; `parse.go` и `runner.go` дают shared primitives; `version.go` хранит semver companion.
- `*_test.go` проверяют наблюдаемые contracts. `documentation_test.go` проверяет наличие regular Markdown-компаньона для каждого Go-файла repository.

## Локальные контракты

- Повторно используйте `Runner` для external processes и держите local/remote behavior за `Installer`.
- Сохраняйте marker/exit-code security attach: auto-install возможен только для точного missing signal.
- Known-installed interactive attach обязан сохранять direct terminal streams; password нельзя читать, хранить или передавать через `sudo -S`.
- Публикация cache, binary, wrapper и state остаётся atomic и ownership-safe.
- Не изменяйте unmanaged SSH content, пользовательские session data или заменённые пользователем managed files. Не записывайте control characters в managed SSH fields.
- Изменение наблюдаемого поведения сопровождается behavioral regression test.
- Для каждого `*.go`, включая `_test.go`, обязателен regular одноимённый `*.md`. Source и companion обновляются вместе.

## Правила работы

Перед изменением читайте корневой [AGENTS.md](../../AGENTS.md), этот документ, целевой Go-файл, его Markdown-компаньон, связанные tests и public contract в `README.md`, если он затронут. Для exported symbols сначала используйте language server для поиска references.

Не смешивайте responsibilities компонентов. Новый state, filesystem side effect или external command документируйте в соответствующем companion и проверяйте error path. При добавлении или переименовании Go-файла обновляйте этот индекс в той же работе.

## Проверка

```sh
go test ./internal/gx
go test ./internal/gx -run 'ИмяИзменённогоТеста'
go test ./...
go test -race ./...
go vet ./...
```

Для CLI, guide или process integration добавляйте относящийся smoke command. Real sudo/SSH scenarios изолируйте в Ubuntu harness `test/integration`; не затрагивайте host users, sessions или SSH config.

## Индекс документации файлов

### CLI, lifecycle и transport

- [app.go](app.go) ↔ [app.md](app.md); [app_test.go](app_test.go) ↔ [app_test.md](app_test.md)
- [install.go](install.go) ↔ [install.md](install.md); [install_test.go](install_test.go) ↔ [install_test.md](install_test.md)
- [installer.go](installer.go) ↔ [installer.md](installer.md); [installer_test.go](installer_test.go) ↔ [installer_test.md](installer_test.md)
- [runner.go](runner.go) ↔ [runner.md](runner.md); [runner_test.go](runner_test.go) ↔ [runner_test.md](runner_test.md)
- [doctor.go](doctor.go) ↔ [doctor.md](doctor.md); [doctor_test.go](doctor_test.go) ↔ [doctor_test.md](doctor_test.md)

### Assets и environment

- [cache.go](cache.go) ↔ [cache.md](cache.md); [cache_test.go](cache_test.go) ↔ [cache_test.md](cache_test.md)
- [config.go](config.go) ↔ [config.md](config.md); [config_test.go](config_test.go) ↔ [config_test.md](config_test.md)
- [extract.go](extract.go) ↔ [extract.md](extract.md); [extract_test.go](extract_test.go) ↔ [extract_test.md](extract_test.md)
- [wrapper.go](wrapper.go) ↔ [wrapper.md](wrapper.md); [wrapper_test.go](wrapper_test.go) ↔ [wrapper_test.md](wrapper_test.md)

### Sessions и SSH

- [root.go](root.go) ↔ [root.md](root.md); [root_test.go](root_test.go) ↔ [root_test.md](root_test.md)
- [session.go](session.go) ↔ [session.md](session.md); [session_test.go](session_test.go) ↔ [session_test.md](session_test.md)
- [sshconfig.go](sshconfig.go) ↔ [sshconfig.md](sshconfig.md); [sshconfig_test.go](sshconfig_test.go) ↔ [sshconfig_test.md](sshconfig_test.md)
- [hooks.go](hooks.go) ↔ [hooks.md](hooks.md); [hooks_test.go](hooks_test.go) ↔ [hooks_test.md](hooks_test.md)
- [completion.go](completion.go) ↔ [completion.md](completion.md); [completion_test.go](completion_test.go) ↔ [completion_test.md](completion_test.md)

### User interaction и utilities

- [help_ru.go](help_ru.go) ↔ [help_ru.md](help_ru.md); [help_ru_test.go](help_ru_test.go) ↔ [help_ru_test.md](help_ru_test.md)
- [parse.go](parse.go) ↔ [parse.md](parse.md); [parse_test.go](parse_test.go) ↔ [parse_test.md](parse_test.md)
- [update.go](update.go) ↔ [update.md](update.md); [update_test.go](update_test.go) ↔ [update_test.md](update_test.md)
- [version.go](version.go) ↔ [version.md](version.md); [version_test.go](version_test.go) ↔ [version_test.md](version_test.md)

### Проверка документации

- [documentation_test.go](documentation_test.go) ↔ [documentation_test.md](documentation_test.md)

## Индекс дочерних DOX-документов

Более глубоких `AGENTS.md` в этом subtree нет.
