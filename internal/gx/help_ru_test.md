# help_ru_test.go

## Назначение

`help_ru_test.go` защищает соответствие embedded русской справки pinned backend и её section selector.

## Защищаемые контракты

`TestRussianManualMatchesPinnedZMXCommands` требует explicit `zmx 1.0.2`, coverage актуальных команд, `--labels` и `print-env`. `TestRussianManualExplainsGXPrefixBoundary` запрещает устаревшее неявное сопоставление `gx d.runner` с `ZMX_SESSION_PREFIX`. `TestRussianHelpSections` проверяет aliases, включая `print-env` и `nested`, exact selected section, trailing newline и русскую error message для unknown section.

`TestRussianGuideCoversGXInterfaces` проверяет новые секции companion, исправленный shorthand и оговорку об атомарности labels.

## Ключевые символы

- `TestRussianManualMatchesPinnedZMXCommands`, `TestRussianManualExplainsGXPrefixBoundary`.
- `TestRussianHelpSections`.

## Входы, выходы и побочные эффекты

Тесты читают compiled-in `helpRU`; filesystem, network и external binary не используются.

## Инварианты и обработка ошибок

При upgrade `zmx` manual нельзя обновлять частично: pinned version, documented commands, aliases и tests должны оставаться согласованными. Upstream `ZMX_SESSION_PREFIX` не должен получать выдуманную gx-specific семантику. Техническое имя asset `zmx_help_ru.md` не должно изменять public guide output.

## Зависимости

`helpRU`, `russianHelp`, standard library `strings` и `testing`.

## Проверка

```sh
go test ./internal/gx -run 'TestRussianManualMatchesPinnedZMXCommands|TestRussianHelpSections'
go run ./cmd/gx guide команды
```
