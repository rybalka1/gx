# parse_test.go

## Назначение

`parse_test.go` фиксирует deterministic parsing и shell quoting primitives, от которых зависят platform lookup и remote command safety.

## Защищаемые контракты

`TestParseZMXVersion` принимает canonical output, а `TestParseZMXVersionRejectsUnknownOutput` требует error без false positive. `TestNormalizePlatform` проверяет Darwin/AMD64/ARM64 mapping к pinned asset keys. `TestShellQuote` фиксирует POSIX apostrophe escaping.

## Ключевые символы

- `TestParseZMXVersion`.
- `TestParseZMXVersionRejectsUnknownOutput`.
- `TestNormalizePlatform`.
- `TestShellQuote`.

## Входы, выходы и побочные эффекты

Tests работают только со strings; I/O, network и processes отсутствуют.

## Инварианты и обработка ошибок

Не расширяйте parser эвристиками, которые могут принять unrelated output. Shell quote expectation — security contract для untrusted script fragments: меняйте его только вместе с review всех caller paths.

## Зависимости

`parseZMXVersion`, `normalizeOS`, `normalizeArch`, `shellQuote`, `testing`.

## Проверка

```sh
go test ./internal/gx -run 'Test(ParseZMXVersion|NormalizePlatform|ShellQuote)'
```
