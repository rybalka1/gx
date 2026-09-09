# DOX framework: cmd/gx

## Назначение

`cmd/gx` владеет executable adapter для CLI `gx`. Package превращает process streams и arguments в вызов `internal/gx`, не реализуя продуктовую логику.

## Зона ответственности

- `main.go` создаёт `gx.App` через `gx.NewApp(os.Stdin, os.Stdout, os.Stderr)`.
- `main.go` передаёт `context.Background()` и `os.Args[1:]` в `App.Run`.
- При ошибке adapter записывает `gx: <ошибка>` в `stderr` и завершает process с non-zero exit code.

Parsing CLI, lifecycle, network, filesystem и пользовательские сообщения, кроме process-level error prefix, принадлежат `internal/gx`.

## Локальные контракты

`main.go` остаётся тонким wrapper вокруг `gx.NewApp` и `App.Run`. Не дублируйте usage, parsing, error formatting product-layer или state management. Сохраняйте process streams без подмены и не поглощайте ошибку `App.Run`.

Изменение executable behavior требует обновить `main.md`, а если изменился пользовательский CLI-контракт — также `README.md` и применимый `internal/gx` DOX.

## Правила работы

Перед изменением читайте корневой [AGENTS.md](../../AGENTS.md), этот документ, [main.go](main.go), [main.md](main.md) и exported contracts в `internal/gx`. Product logic добавляйте в `internal/gx`, а не в `main.go`.

## Проверка

```sh
go test ./cmd/gx
tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT
go build -o "$tmpdir/gx" ./cmd/gx
rm -rf "$tmpdir"
trap - EXIT
```

Для изменения process-level behavior дополнительно запустите собранный binary с соответствующими arguments.

## Индекс документации файлов

- [main.go](main.go) ↔ [main.md](main.md)

## Индекс дочерних DOX-документов

Более глубоких `AGENTS.md` в этом subtree нет.
