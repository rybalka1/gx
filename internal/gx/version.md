# version.go

## Назначение

`version.go` хранит semver-релиз самого companion CLI `gx`, отдельно от pinned версии backend `zmx`.

## Реализованное поведение

Константа `GXVersion` — единственный source of truth для `gx --version` и `gx -V`. Команда `gx version [host]` эту константу не использует: она печатает установленный `zmx`.

## Ключевые символы

- `GXVersion`

## Входы, выходы и побочные эффекты

Файл не читает runtime input и не создаёт side effects.

## Инварианты и обработка ошибок

Значение должно совпадать с Git-тегом релиза `gx`. Нельзя подменять его версией `zmx` из `DefaultConfig`. На tag pipeline `TestGXVersionMatchesReleaseTag` сверяет константу с `CI_COMMIT_TAG`.

## Зависимости

Нет. Потребитель — `app.go`.

## Проверка

```sh
go test ./internal/gx -run 'TestGXVersion'
```
