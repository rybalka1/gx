# installer.go

## Назначение

`installer.go` задаёт transport boundary, через который lifecycle code одинаково работает local и remote, не зная деталей shell, SSH и SCP.

## Реализованное поведение

`Installer` предоставляет `Platform`, `Run`, `Output` и `Put`. `localInstaller` нормализует runtime platform, запускает `sh -lc` и atomically публикует executable через temporary sibling и rename. `remoteInstaller` запрашивает `uname -s && uname -m` через `ssh`, выполняет quoted script через `ssh` и копирует file через `scp`.

## Ключевые символы

- `Installer` — общий lifecycle interface.
- `newLocalInstaller`, `localInstaller`.
- `newRemoteInstaller`, `remoteInstaller`.

## Входы, выходы и побочные эффекты

Входы — `context`, shell script, source/destination paths и optional SSH host. Side effects — external processes и publication destination. `Output` возвращает captured standard output для platform/version/session queries.

## Инварианты и обработка ошибок

Remote scripts всегда shell-quoted; OpenSSH config не парсится вручную. Local `Put` публикует executable atomically и сохраняет destination mode. Ошибки runner и copy не скрываются; cleanup временного файла выполняется при failure.

## Зависимости

`Runner`, `Platform`, parse helpers, `os`, `filepath`, `runtime` и системные `sh`, `ssh`, `scp`.

## Проверка

```sh
go test ./internal/gx -run 'Test(LocalInstaller|RemoteInstaller)'
```
