# installer_test.go

## Назначение

`installer_test.go` проверяет local/remote implementations общего `Installer` boundary.

## Защищаемые контракты

`TestLocalInstallerPlatform` фиксирует normalization runtime names. `TestLocalInstallerPutPublishesExecutableAtomically` проверяет executable mode, replacement и отсутствие partial destination. `TestRemoteInstallerUsesSSHAndSCP` проверяет platform probe, quoted remote shell invocation и transfer через `scp`.

## Ключевые символы

- `TestLocalInstallerPlatform`.
- `TestLocalInstallerPutPublishesExecutableAtomically`.
- `TestRemoteInstallerUsesSSHAndSCP`.

## Входы, выходы и побочные эффекты

Local publication выполняется в `t.TempDir`; remote activity моделирует `fakeRunner`. Реальный SSH/SCP не вызывается.

## Инварианты и обработка ошибок

Remote test сравнивает command shape, поэтому transport изменение требует обновить expected invocation осознанно. Local test защищает atomic rename guarantee, необходимую lifecycle rollback и user safety.

## Зависимости

`localInstaller`, `remoteInstaller`, `fakeRunner`, `remoteShellKey`, `filepath`, `os`, `context`.

## Проверка

```sh
go test ./internal/gx -run 'Test(LocalInstaller|RemoteInstaller)'
```
