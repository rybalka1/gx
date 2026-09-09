# runner_test.go

## Назначение

`runner_test.go` проверяет bounded concurrent capture, от которого зависит безопасное распознавание attach marker в PTY output.

## Защищаемые контракты

`TestOSRunnerRunCaptureHandlesConcurrentStreams` запускает process с многократными stdout/stderr и exit `127`; он требует, чтобы capture сохранил marker из merged tail, streams не вызвали race/deadlock, а exit error дошёл до caller. `TestOutputMarkerOnlyInChildStderr` доказывает, что marker в command context не подменяет child stderr. `TestTailCaptureKeepsNewestBytes` проверяет trimming oldest bytes при limit. `TestSSHCompatEnvRemapsGhosttyTerm` фиксирует remap Ghostty TERM только для `ssh`/`scp`.

`TestOSRunnerOutputCancelsProcessGroup` проверяет прекращение потомка и сохранение stderr/context error. `TestOSRunnerOutputBoundsInheritedPipes` проверяет ограничение ожидания pipes после завершения родительского процесса.

## Ключевые символы

- `TestOSRunnerRunCaptureHandlesConcurrentStreams`.
- `TestTailCaptureKeepsNewestBytes`.
- `TestSSHCompatEnvRemapsGhosttyTerm`.

## Входы, выходы и побочные эффекты

Первый test запускает локальный `sh` только с deterministic script; output направляется `io.Discard`. Второй test работает в памяти.

## Инварианты и обработка ошибок

Capture должен сохранять newest marker при output больше limit и не раздувать memory. Нельзя заменить concurrent-safe buffer на unsynchronized `bytes.Buffer`: stdout/stderr могут писаться параллельно.

## Зависимости

`OSRunner`, `tailCapture`, `context`, `io`, `testing` и локальный POSIX `sh`.

## Проверка

```sh
go test ./internal/gx -run 'TestOSRunnerRunCaptureHandlesConcurrentStreams|TestTailCaptureKeepsNewestBytes|TestSSHCompatEnvRemapsGhosttyTerm'
```
