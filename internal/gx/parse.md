# parse.go

## Назначение

`parse.go` содержит маленькие deterministic helpers для нормализации platform, parsing output и безопасного построения POSIX shell literals.

## Реализованное поведение

`nonEmptyLines` trim-ит и отбрасывает пустые строки. `normalizeOS` переводит `darwin` в `macos`; `normalizeArch` переводит `amd64`/`arm64` в asset names `x86_64`/`aarch64`. `parseZMXVersion` находит строку с первым field `zmx`. `shellQuote` возвращает single-quoted literal и экранирует apostrophe POSIX-последовательностью.

## Ключевые символы

- `nonEmptyLines`.
- `normalizeOS`, `normalizeArch`.
- `parseZMXVersion`.
- `shellQuote`.

## Входы, выходы и побочные эффекты

Все функции принимают strings и возвращают values/errors без I/O или mutable global state.

## Инварианты и обработка ошибок

Normalization сравнивает case-insensitively после trim и не придумывает unsupported platform. `parseZMXVersion` возвращает error для output без exact `zmx <version>`. `shellQuote` используется для untrusted fragment shell command; не заменяйте его string concatenation.

## Зависимости

Standard library `fmt` и `strings`; helpers используются installer, sessions, SSH и lifecycle code.

## Проверка

```sh
go test ./internal/gx -run 'Test(ParseZMXVersion|NormalizePlatform|ShellQuote)'
```
