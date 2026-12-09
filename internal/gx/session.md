# session.go

## Назначение

`session.go` разрешает local/remote user-session targets, выбирает `z.user.N` и содержит общий first-gap selector для numbered sessions.

## Реализованное поведение

`ResolveSession` принимает SSH host и optional explicit session; при пропущенной session оставляет имя пустым для automatic selection. `Companion.User` сохраняет одно-SSH fast path для explicit remote session, а local либо auto-named flow сначала получает short names, effective remote `ZMX_SESSION_PREFIX` и current session, затем запускает прямой interactive attach. `nextNumberedSession` выбирает первый свободный full `<prefix>N`, включая gaps. В `SessionTarget` остаётся logical name. Долгоживущий attach передаёт его zmx вместе с prefix; вызов из уже открытой session очищает prefix только у короткого процесса zmx.

`validateHost` запрещает empty host, prefix `-`, whitespace, control characters и `:`; последний случай направляет пользователя к OpenSSH Host alias вместо SCP-style address. Explicit session trim-ится и передаётся буквально.

В ответе preflight только первая строка `GX_PREFIX=` и вторая строка `GX_CURRENT=` задают метаданные. Последующие строки являются именами сессий, даже если начинаются с этих же префиксов.

## Ключевые символы

- `SessionTarget` — `Host`, `Session` и native upstream `Labels`.
- `ResolveSession`, `localSessionTarget`, `validateSession`, `validateHost`.
- `Companion.User`, `shortSessionNames`.
- `nextNumberedSession`, `userSessionPrefix`.

## Входы, выходы и побочные эффекты

Parsing helpers принимают строки и возвращают `SessionTarget` либо validation error без side effects. `Companion.User` может выполнить local shell, SSH list и interactive attach через `Installer`/`Runner`.

## Инварианты и обработка ошибок

Только один или два remote target arguments допустимы. Explicit session не может быть empty после trim. Host validation выполняется до SSH. Auto selection учитывает только exact full names и остаётся best-effort без межпроцессной блокировки. Локальное окружение не подменяет prefix удалённого хоста. Missing install распознаётся только по marker из child stderr и exact exit `127`.

## Зависимости

`Companion`, `Installer`, attach helpers и standard library `context`, `errors`, `fmt`, `strings`, `unicode`; потребляется `App` и root flow.

## Проверка

```sh
go test ./internal/gx -run 'Test(ResolveSession|NextNumberedSession|BareGX|RemoteShorthand)'
```
