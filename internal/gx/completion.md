# completion.go

## Назначение

`completion.go` выдаёт scripts для Bash, Zsh и Fish и реализует внутренний completion endpoint без SSH и update checks.

## Реализованное поведение

`completionScript` возвращает shell-specific script для `gx completions <shell>`. Script вызывает скрытую команду `gx _complete`; `App.complete` выбирает commands, flags, managed SSH aliases и, только для local `attach`/`kill`, short list уже установленного zmx. Prefix full session name снимается только при такой local подсказке.

После delimiter `--` endpoint ничего не предлагает. Он не запускает update checks и не соединяется с удалённым host; ошибка чтения local state даёт неполный список, а не ошибку completion.

Zsh передаёт каждый элемент массива `words` отдельным аргументом, включая пустое текущее слово и значения с пробелами или кавычками.

Fish передаёт пустое текущее слово отдельным аргументом: после `--shell ` доступны имена shells.

## Ключевые символы

- `completionScript` — текст script для поддерживаемого shell.
- `App.complete` — локальный выбор и фильтрация кандидатов.

## Входы, выходы и побочные эффекты

Входы — shell name либо words текущей completion. Output scripts и candidates пишутся в configured stdout. Local preflight при необходимости вызывает установленный zmx с коротким timeout; files не изменяются.

## Инварианты и обработка ошибок

Поддерживаются только `bash`, `zsh` и `fish`. Completion не исполняет слова после `--`, не делает SSH и не может инициировать auto-install.

## Зависимости

`App`, `SSHConfigManager`, `Companion.sessionPreflight`, `slices`, `strings`, `context` и `time` из standard library.

## Проверка

```sh
go test ./internal/gx -run TestCompletion
```
