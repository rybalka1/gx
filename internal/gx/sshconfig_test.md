# sshconfig_test.go

## Назначение

`sshconfig_test.go` защищает parser и editor managed SSH block от потери user configuration, unsafe adoption и non-idempotent writes.

## Защищаемые контракты

`TestParseSSHConfigRoundTripUnmanaged`, `TestParseManagedHostsAndRoundTrip`, `TestEmptyManagedBlockPreserved` проверяют exact preservation/round trip. `TestParseRejectsPatternInManaged` и `TestParseRejectsMultiAliasAndDuplicateHost` запрещают ambiguous managed entries. `TestSplitSSHDirectiveEqualsForms` принимает supported directive syntax.

`TestSSHConfigManagerAddIdempotentAndBackup`, `TestSSHConfigManagerDryRunNoWrite`, `TestSSHConfigManagerEditPreservesExtra`, `TestSSHConfigManagerRemoveRequiresYes`, `TestSSHConfigManagerCreateMissingFile` проверяют writes. `TestSSHConfigManagerAdopt`, `TestSSHConfigManagerRejectsRemoteCommandAdopt`, `TestSSHConfigManagerEditAdoptRequiresHostName`, `TestSSHConfigManagerEditRejectsEmptyHostName`, `TestSSHConfigManagerRejectsDuplicateUnmanaged` покрывают adoption validation. `TestSSHConfigEffectiveValues` использует настоящий `ssh -G` для priority и quoted value. `TestSSHIdentityListSurvivesAdoptAndEdit` и `TestSSHConfigParsesEscapedIdentityFileSpace` сохраняют all identities/order и escaped spaces. `TestSSHRejectsPatternsStaleWritesAndAmbiguousMove` проверяет patterns, stale write, boundary ambiguity и lock. `TestSSHConfigManagerRejectsControlCharactersInFields` запрещает newline/NUL в каждом whitelisted field на `Add`/`Edit` и проверяет, что file не меняется.

`TestSSHIdentityEscapingSurvivesAdoptEditAndAdd` сравнивает все IdentityFile через настоящий `ssh -G` до и после adopt/edit/add: проверяются обратный слеш, кавычки, пробелы и границы комментариев. `TestSSHManagedBlockMovePreservesEffectiveConfig` проверяет перенос старого блока с прежним и новым trailer, сохранение unmanaged текста и эффективных настроек существующих hosts.

## Ключевые символы

- Все `TestParse…`, `TestSSHConfigManager…`, `TestSplitSSHDirectiveEqualsForms`.
- Constants `sshManagedBegin`/`sshManagedEnd` из production fixture contract.

## Входы, выходы и побочные эффекты

Каждый test создаёт temporary config и проверяет files/backups/diffs там. Реальный `~/.ssh/config` не читается и не изменяется.

## Инварианты и обработка ошибок

Любая new directive или CLI flag требует test на preservation. `Remove` и `--adopt` требуют `--yes`. Tests должны продолжать доказывать, что `RemoteCommand` не попадает в managed block, unmanaged Host не переписывается молча, а control characters в field values не записываются как extra directives.

## Зависимости

`SSHConfigManager`, parsing/rendering functions, standard filesystem fixtures и `strings`.

## Проверка

```sh
go test ./internal/gx -run 'Test(ParseSSHConfig|ParseManaged|ParseRejects|SSHConfigManager|SplitSSHDirective)'
```
