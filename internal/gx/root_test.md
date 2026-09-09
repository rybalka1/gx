# root_test.go

## Назначение

`root_test.go` проверяет CLI options, first-gap selection, create/reattach distinction и secure missing-zmx fallback root workflow.

## Защищаемые контракты

`TestParseRootArgs` принимает supported `--host`, `--no-auto-install` и positive number; `TestParseRootArgsRejectsInvalidInput` отклоняет duplicate/unknown/nonpositive input. `TestNextRootSessionUsesFirstExactGap` игнорирует похожие имена и выбирает первый реальный gap.

`TestRootExistingSessionSkipsSudo` требует reattach без create command. `TestRootCreatesSessionWithExactCommand` фиксирует environment, `zmx list`-based ожидание attached client с temporarily unset `ZMX_SESSION`/`ZMX_SESSION_PREFIX` (без фиксированной startup delay) и `sudo --preserve-env` command. `TestRootRemoteUsesDirectInteractiveRunnerForSudoInput` запрещает capture path и требует `ssh -tt`; переход из attached user-session проверяется real PTY harness в `test/integration/root_from_user.exp`.

`TestRootDirectExit127RequiresTrustedMissingProbe` требует повторной marker-проверки после direct exit `127`. `TestRootAutoInstallsMissingZMXAndRetriesOnce` и `TestRootMissingFallbackPolicy` покрывают local/remote trusted marker, single retry, `--no-auto-install` и nontrusted failures.

`TestRootBootstrapWaitsForOwnClient` исполняет bootstrap с тестовыми zmx/sudo/date: чужой attached client не разрешает sudo, собственный разрешает с сохранением namespace, истечение 30 секунд завершает только bootstrap.

## Ключевые символы

- `TestParseRootArgs`, `TestParseRootArgsRejectsInvalidInput`.
- `TestNextRootSessionUsesFirstExactGap`.
- `TestRootExistingSessionSkipsSudo`, `TestRootCreatesSessionWithExactCommand`, `TestRootRemoteUsesDirectInteractiveRunnerForSudoInput`.
- `TestRootDirectExit127RequiresTrustedMissingProbe`, `TestRootAutoInstallsMissingZMXAndRetriesOnce`, `TestRootMissingFallbackPolicy`.
- `TestRootBootstrapWaitsForOwnClient`.

## Входы, выходы и побочные эффекты

Тесты используют `fakeRunner`, offline cache и local HTTP fixture. Проверка bootstrap запускает POSIX shell и тестовые executable files во временном каталоге; настоящие `sudo`, SSH и zmx session не запускаются.

## Инварианты и обработка ошибок

Existing session не получает duplicate privilege escalation. Только trusted marker вместе с exact exit code открывает install path. Root command должен сохранять `ZMX_HOME`/`ZMX_DIR`, ждать по `clients>0` initial client с temporarily unset `ZMX_SESSION` и `ZMX_SESSION_PREFIX` и использовать direct Runner, иначе prompt/input либо socket namespace расходятся.

## Зависимости

`parseRootArgs`, `nextRootSession`, `Companion.Root`, `App.root`, shared app/cache fixtures.

## Проверка

```sh
go test ./internal/gx -run 'Test(ParseRootArgs|NextRootSession|Root)'
```
