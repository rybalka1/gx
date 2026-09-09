# app_test.go

## Назначение

`app_test.go` проверяет CLI-level contracts `App.Run`, включая parsing, dispatch, interactive attach fallback и Host subcommands.

## Защищаемые контракты

`TestHelp` и `TestGuideShowsRussianManual` проверяют usage и оба имени guide. `TestGXVersionFlags` проверяет `gx --version` и `-V`. `TestStatusPrintsLocalSnapshot` проверяет local status: missing zmx, установленный zmx и отказ extra arguments. `TestBareGXCreatesFirstFreeLocalUserSession` и `TestRemoteShorthandWithoutSessionListsThenAttachesDirectly` фиксируют `z.user.N`, list-before-auto и direct attach. Parsing tests покрывают local default, `--host`, shorthand, trailing command и delimiter.

`TestAttachUsesOneSSHWithoutProbe` сохраняет fast path explicit remote session. `TestAttachAutoInstallsMissingZMXAndRetriesOnce`, `TestAttachDoesNotInstallOnOtherSSHFailure`, `TestAttachDoesNotInstallForUntrustedMissingText`, `TestAttachNoAutoInstallFlag` защищают marker/exit-code policy.

`TestLegacyCommandsAreRejected`, `TestReservedCommandsNotAttach`, `TestHostCommandNotAttach`, `TestHostRemoveRejectsFieldFlags` защищают dispatch boundaries. `init` остаётся reserved; `status` — отдельная команда. `TestCachePath`, `TestHostAddListShowRemove`, `TestHostAdoptViaCLI`, `TestHostAddRejectsControlCharactersInFields` проверяют observable cache/host behavior, включая отказ записать SSH config при newline в `--hostname`. Parsing cases фиксируют `--labels` и delimiter; отдельные component tests покрывают hooks, `list --short`, `doctor --sessions` и completion endpoint.

`TestAttachLabelsAndDelimiter` проверяет labels и защищённые delimiter аргументы в attach и remote shorthand. `TestListShortDispatch` и `TestDoctorSessionsDispatch` проверяют новые диагностические ветки CLI.

## Ключевые символы

- `fakeRunner` — in-memory `Runner` с command recording, output и simulated exit errors.
- `fakeExitError` — exit-code fixture.
- `commandKey`, `remoteShellKey`, `testConfig`, `testApp` — shared deterministic setup.

## Входы, выходы и побочные эффекты

Tests используют `t.TempDir`, offline cache и `httptest.Server`; external SSH, user config и real cache не затрагиваются. Buffers позволяют проверять stdout/stderr.

## Инварианты и обработка ошибок

Тесты различают trusted marker от похожего text и exit `127` от других failures. Новый CLI command должен быть явно проверен, чтобы не попасть в default attach path.

## Зависимости

`App`, `Companion`, `AssetCache`, SSH manager, test archive helper из `cache_test.go`, `httptest` и standard library fixtures.

## Проверка

```sh
go test ./internal/gx -run 'Test(Help|Guide|GXVersion|Status|Attach|BareGX|RemoteShorthand|Legacy|CachePath|Host|Reserved)'
```
