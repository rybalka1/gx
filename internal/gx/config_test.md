# config_test.go

## Назначение

`config_test.go` фиксирует provenance текущего pinned `zmx` release metadata.

## Защищаемые контракты

`TestDefaultConfigUsesPinnedGitHubRelease` проверяет version `1.0.2`, полный набор supported platforms и exact official GitHub Releases URL, archive SHA256 и binary SHA256 каждого asset. Тест не допускает тихую подмену metadata на `latest`, иной host или непроверяемый checksum.

## Ключевые символы

- `TestDefaultConfigUsesPinnedGitHubRelease`.

## Входы, выходы и побочные эффекты

Тест вызывает только `DefaultConfig` и не выполняет HTTP, filesystem I/O или external commands.

## Инварианты и обработка ошибок

При сознательном upgrade pinned version необходимо обновить одновременно `config.go`, exact expected metadata здесь, embedded manual references и relevant docs. Добавление platform требует test expectation для её URL, archive SHA256 и binary SHA256.

## Зависимости

`DefaultConfig`, `Config`, `Platform`, `Asset`, standard library `strings` и `testing`.

## Проверка

```sh
go test ./internal/gx -run TestDefaultConfigUsesPinnedGitHubRelease
```
