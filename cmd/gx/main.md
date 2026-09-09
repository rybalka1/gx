# main.go

## Назначение

`main.go` — process-level entry point binary `gx`. Он связывает стандартные потоки и arguments процесса с product-layer `internal/gx`.

## Реализованное поведение

`main` создаёт `gx.App` через `gx.NewApp`, передаёт `context.Background()` и `os.Args[1:]` в `App.Run`. Ошибка выводится в `os.Stderr` с неизменным prefix `gx:`; после этого process завершается кодом `1`.

## Ключевые символы

- `main` — единственная точка управления жизненным циклом процесса.

## Входы, выходы и побочные эффекты

Входы — `os.Stdin` и command-line arguments. Выходы `App` направляются в исходные `os.Stdout`/`os.Stderr`; adapter добавляет только error prefix и вызывает `os.Exit(1)`.

## Инварианты и обработка ошибок

Product error нельзя поглощать или переформатировать без `gx:`. В этом package не должно появляться parsing CLI, SSH, cache или filesystem logic: это нарушает единственную реализацию в `internal/gx`.

## Зависимости

Standard library `context`, `fmt`, `os` и `github.com/rybalka1/gx/internal/gx`.

## Проверка

```sh
go test ./cmd/gx
tmpdir="$(mktemp -d)" && go build -o "$tmpdir/gx" ./cmd/gx && rm -rf "$tmpdir"
```

Smoke check ошибки: запустить собранный binary с некорректными arguments и проверить `gx:` и non-zero exit code.
