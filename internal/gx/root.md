# root.go

## Назначение

`root.go` реализует `z.root.N` sessions без запуска `zmx` от root: root shell живёт внутри обычной zmx-session и использует тот же user-owned socket namespace.

## Реализованное поведение

`Companion.Root` читает short session names вместе с effective prefix, выбирает explicit `z.root.N` либо первый свободный положительный number с заполнением gaps. Существующая session reattach-ится без command и без нового `sudo`. Новая получает `rootShellCommand`: он экспортирует `ZMX_HOME`/`ZMX_DIR`, через `rootClientReadyCommand` опрашивает pinned `zmx list` с временно unset `ZMX_SESSION` и ждёт `clients>0` именно для текущей full session не дольше 30 секунд, затем запускает `sudo --preserve-env=ZMX_SESSION,ZMX_HOME,ZMX_DIR -i`.

После preflight root использует прямой interactive attach, поэтому local process либо `ssh -tt` наследует terminal stdin/stdout/stderr без capture pipe. При вызове из user-session shared switch path сначала запускает public `zmx run -d` bootstrap, затем переключает terminal. `gx` не читает и не хранит sudo password. Общий `shortSessionNames` преобразует только trusted marker/exit pair в `errZMXMissing`, чтобы `App.root` мог выполнить один install/retry.

## Ключевые символы

- `rootClientReadyCommand`, `rootShellCommand`.
- `Companion.Root`.
- `nextRootSession`.

## Входы, выходы и побочные эффекты

Входы — context, optional host, requested number. Выход — attach error либо nil. Side effects идут через short-name probe и direct attach; на новой session `sudo` запускается только внутри user-owned zmx process.

## Инварианты и обработка ошибок

Negative number запрещён; number `0` означает автоматический выбор. Нестрогий text error не запускает install. Новый root shell не запускает `sudo` до подключения хотя бы одного zmx client; probe временно сбрасывает `ZMX_SESSION` и `ZMX_SESSION_PREFIX`, потому что `zmx list` из собственной session не учитывает её attach client. `sleep 0.05` задаёт только частоту polling и не является критерием готовности. Existing session не получает ожидание или второй root shell. `zmx`/sockets не становятся root-owned.

## Зависимости

`Companion`, `SessionTarget`, numbered selector и standard library `context`, `fmt`, `errors`.

## Проверка

```sh
go test ./internal/gx -run 'Test(ParseRootArgs|NextRootSession|Root)'
```
