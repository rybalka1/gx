# runner.go

## Назначение

`runner.go` изолирует external process execution от business logic и позволяет tests подменять commands детерминированным fake.

## Реализованное поведение

`Runner` разделяет streaming `Run` и captured `Output`; `CapturingRunner` добавляет `RunCapture` для attach, где marker может оказаться в объединённом PTY output. `OSRunner.Run` передаёт configured streams в `exec.CommandContext`. `OSRunner.Output` возвращает stdout и structured `processOutputError`, который хранит фактический stderr и исходный process error.

`Output` запускает captured-процессы в отдельной Unix process group и при отмене context завершает эту группу. `WaitDelay` ограничивает дополнительное ожидание унаследованных pipes ста миллисекундами, в том числе если потомок отделился от группы. Context error и исходный process error сохраняются вместе. `Run` и `RunCapture` используют прежнее управление терминалом.

`OSRunner.RunCapture` транслирует stdout/stderr в configured writers и одновременно держит последние 16 KiB в thread-safe `tailCapture`.

Для `ssh` и `scp` `OSRunner` подменяет `TERM=xterm-ghostty` и `TERM=ghostty` на `xterm-256color`: gx запускает эти бинарники напрямую, без shell-функции `ssh()`. Локальные команды (`sh`, `zmx`) TERM не меняют.

## Ключевые символы

- `Runner`, `CapturingRunner`, `OSRunner`, `processOutputError`.
- `OSRunner.Run`, `Output`, `RunCapture`, `command`.
- `sshCompatEnv`, `envValue`, `replaceEnv`.
- `tailCapture`, `Write`, `String`.

## Входы, выходы и побочные эффекты

Входы — context, executable, arguments и configured streams. Side effect — запуск child process и запись в streams. Capture output ограничен, поэтому memory не зависит от объёма interactive process output.

## Инварианты и обработка ошибок

Context передаётся `exec.CommandContext`. Nil configured output безопасно заменяется `io.Discard`. `tailCapture` synchronizes concurrent writes и всегда сохраняет newest bytes. `processOutputError.Unwrap` сохраняет exact exit status, а отдельный `Stderr` позволяет missing-marker logic проверять только child output, а не serialized command text.

## Зависимости

Standard library `os/exec`, `os`, `context`, `io`, `bytes`, `strings`, `sync`, `errors`, `syscall`, `time`; используется `Installer`, `Companion` и `App`.

## Проверка

```sh
go test ./internal/gx -run 'TestOSRunnerRunCaptureHandlesConcurrentStreams|TestTailCaptureKeepsNewestBytes|TestSSHCompatEnvRemapsGhosttyTerm'
```
