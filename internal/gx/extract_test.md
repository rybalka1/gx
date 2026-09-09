# extract_test.go

## Назначение

`extract_test.go` проверяет, что archive extraction принимает только безопасную форму pinned binary.

## Защищаемые контракты

`TestExtractZMXRequiresExactRegularEntry` покрывает valid exact `zmx` regular file и отклоняет absent entry, prefixed/path-like name, directory, symlink, duplicate entry и oversized payload. Он проверяет успешное содержимое output и errors для каждой неподходящей archive shape.

## Ключевые символы

- `TestExtractZMXRequiresExactRegularEntry`.
- `writeArchiveHeaders` — временный gzip-tar fixture writer.

## Входы, выходы и побочные эффекты

Fixtures и extracted binary существуют только в `t.TempDir`. Test не использует HTTP или user cache.

## Инварианты и обработка ошибок

Fixtures должны выражать реальные tar `Typeflag`, а не только name: security contract зависит от exact regular entry. При изменении size limit добавьте boundary case, а не удаляйте oversized check.

## Зависимости

`extractZMX`, `maxZMXBinarySize`, `archive/tar`, `compress/gzip`, `os`, `filepath`.

## Проверка

```sh
go test ./internal/gx -run TestExtractZMXRequiresExactRegularEntry
```
