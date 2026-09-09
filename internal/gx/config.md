# config.go

## Назначение

`config.go` хранит единственный source pinned release metadata для установки `zmx`.

## Реализованное поведение

`DefaultConfig` возвращает version `0.8.1` и map официальных GitHub Releases URLs с SHA256 archive и SHA256 извлечённого `zmx` для Linux `x86_64`/`aarch64` и macOS `x86_64`/`aarch64`. Archive SHA256 совпадает с соседним GitHub asset `*.tar.gz.sha256`; binary SHA256 закреплён в source и не читается с GitHub в runtime.

## Ключевые символы

- `Config` — pinned version и assets по platform.
- `Platform` — нормализованная пара `OS`/`Arch`.
- `Asset` — официальный `URL`, archive `SHA256` и extracted `BinarySHA256`.
- `DefaultConfig` — конструктор текущего pinned набора.

## Входы, выходы и побочные эффекты

Файл не принимает runtime input и не создаёт side effects. Его структура передаётся cache, installer и update layer.

## Инварианты и обработка ошибок

Каждый asset должен быть официальным release archive с SHA256 архива и SHA256 извлечённого `zmx`, оба длиной 64 hexadecimal characters. Нельзя подменять metadata GitHub `latest`, package manager, runtime `.sha256` file или найденным binary. Platform key должен совпадать с output normalization.

## Зависимости

Только standard language features; `Platform` и `Asset` потребляют `cache.go` и `installer.go`.

## Проверка

```sh
go test ./internal/gx -run TestDefaultConfigUsesPinnedGitHubRelease
```
