# app.go

## Назначение

`app.go` собирает runtime dependencies и является канонической точкой parsing/dispatch CLI. Он отделяет management commands от local/remote user attach и SSH shorthand, управляет interactive notices и безопасным auto-install fallback.

## Реализованное поведение

`NewApp` создаёт `OSRunner`, `DefaultConfig`, `AssetCache`, `Companion`, `updateChecker` и `SSHConfigManager`. Пустой `App.Run` создаёт первую свободную локальную `z.user.N`; `attach`/`a` работают локально без `--host`, а default dispatch сохраняет remote shorthand `gx <host> [session]`. `gx --version` и `-V` печатают `GXVersion` companion; `gx version [host]` остаётся версией установленного `zmx`. `gx status` печатает локальный snapshot: companion version, pinned zmx, cache path и установленный `zmx` либо `missing`. Остальные команды имеют явный dispatch.

`parseAttachArgs` разбирает optional `--host`, session, native upstream `--labels`, trailing command, `--no-auto-install` и delimiter `--`. `parseRemoteAttachArgs` трактует первый positional как SSH host и сохраняет те же labels. `configure` dispatch-ит opt-in `--shell bash|zsh|fish --env-hook|--remove-env-hook` с `--dry-run`; `list --short`, `doctor --sessions` и `completions <shell>` имеют отдельные handlers. Hidden `_complete` обслуживает shell scripts из local data.

User attach и `root` показывают notice только после HTTP-подтверждённого latest в этом процессе, запускают background refresh и делают install/retry ровно один раз только при `errZMXMissing`.

Краткая usage-справка перечисляет labels, hooks, completion и диагностические флаги в соответствии с README.

## Ключевые символы

- `App`, `NewApp`, `App.Run` — composition и dispatch.
- `user`, `root`, `status`, `beginInteractive`, `finishInteractive` — interactive lifecycle и local snapshot.
- `userArgs`, `parseAttachArgs`, `parseRemoteAttachArgs`, `parseRootArgs`, `parseConfigureArgs`, `parseHostBool`, `runCache`, `runHost` — CLI boundaries.

## Входы, выходы и побочные эффекты

Вход — arguments и process streams. Команды делегируются `Companion`, `AssetCache` и `SSHConfigManager`; notices пишутся в configured streams и могут записываться в local log. Local/remote attach инициируется только через `Companion`.

## Инварианты и обработка ошибок

Reserved `init`, `bootstrap` и `--upgrade-zmx` не должны превращаться в attach. `status` — реализованная local команда, не SSH host. Named `attach` требует `--host` для SSH; positional host в этой форме не поддерживается. Delimiter защищает command arguments from gx flag parsing. Completion не делает SSH или update check. Update check не задерживает interactive path. Любая ошибка parsing или delegated operation возвращается вызывающему adapter без скрытия.

## Зависимости

`Companion`, `AssetCache`, `updateChecker`, `SSHConfigManager`, `Runner`, standard library `flag`, `net/http` и I/O interfaces.

## Проверка

```sh
go test ./internal/gx -run 'Test(Help|GuideShowsRussianManual|GXVersion|Status|Attach|BareGX|RemoteShorthand|Host|CachePath|ReservedCommands)'
```
