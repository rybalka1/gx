# install_test.go

## Назначение

`install_test.go` проверяет lifecycle `Companion`: verified install, ownership protection, managed publication/migration и local/remote session commands.

## Защищаемые контракты

`TestRemoteInstallUsesCacheAndInstaller` фиксирует cache-first remote publication. `TestInstallRefusesVersionChangingUpgradeWithLiveSessions` отклоняет замену client binary при active sessions и требует имя живой session в ошибке, а `TestInstallRefusesUnmanagedZMXWithoutForce` не допускает overwrite foreign install. `TestInstallRollsBackWhenPublishedBinaryFails` проверяет rollback. `TestUninstallRefusesReplacedManagedBinary` и `TestOwnershipEmptyForOrphanStateAndBrokenWrapper` защищают user replacement.

`TestAttachKeepsPrefixOnInitialClient` требует логическое имя и сохранённый prefix у первого client, чтобы daemon сессии унаследовал его. `TestAttachInsidePrefixedSessionClearsPrefixForSwitch` при переходе из открытой session очищает prefix и оставляет логическое имя. `TestRemoteAttachUsesTargetPrefixNotLocalPrefix` проверяет ту же развилку в remote script и отсутствие локального prefix. `TestConfigureRequiresBinary`, `TestConfigureMigratesManagedV2Wrapper`, `TestConfigureRefusesForeignWrapper` фиксируют guarded wrapper lifecycle. `TestPublicationFailuresPreserveOriginals` воспроизводит failures до backup, между publish и при restore. `TestLifecycleLockExcludesOtherOperations` проверяет shared lock. `TestOwnershipRejectsModifiedWrapperWithMarker` и `TestUninstallPreservesBrokenUserSymlink` сохраняют user changes. `TestSessionCommandsAreLocalOrRemote` проверяет transport selection, `TestDoctorReportsManagedOwnership` — observable doctor state.

`TestConfigureMigratesManagedV3Wrapper` проверяет успешную миграцию штатного v3 wrapper со старым двухполевым state, используя общий сценарий с v2.

## Ключевые символы

- Все `Test…` выше.
- `containsCall` — проверяет recorded fakeRunner commands.

## Входы, выходы и побочные эффекты

Tests изолируют `HOME`, используют `t.TempDir`, local `httptest.Server`, test cache и `fakeRunner`. Реальные remote host, user binary и state не изменяются.

## Инварианты и обработка ошибок

Managed state SHA256 должен согласовываться с binary и exact wrapper digest. Version-changing upgrade не может заменить client при live sessions, даже с `--force`. Failure после partial publish должен восстановить только затронутые исходные files и сохранить backup при failed restore. New lifecycle side effect обязан иметь test для happy path и ownership/error path.

## Зависимости

`Companion`, `AssetCache`, `Config`, `fakeRunner`, `testConfig`, `testZMXArchive` и filesystem/HTTP fixtures.

## Проверка

```sh
go test ./internal/gx -run 'Test(RemoteInstall|Install|Uninstall|Ownership|Configure|SessionCommands|Doctor)'
```
