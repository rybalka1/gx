# wrapper.go

## Назначение

`wrapper.go` генерирует POSIX wrapper v3 для `$HOME/.local/bin/zmx`. Wrapper стабилизирует user-owned `ZMX_DIR` для local terminal, SSH и root shell внутри zmx-session.

## Реализованное поведение

`zmxWrapper` возвращает executable shell script с marker `# gx-zmx-wrapper-v3`. Script разрешает absolute и relative symlink chain `$0`, находит соседний `zmx.bin` и выполняет его. Precedence environment: explicit `ZMX_DIR`, затем explicit `ZMX_HOME`, затем для uid `0` home `SUDO_USER` через `getent` либо `dscl`, иначе `HOME`.

При default directory script создаёт `$ZMX_HOME/.local/state/zmx/run` с mode `0750` или допустимым octal `ZMX_DIR_MODE` из трёх/четырёх цифр. Некорректный `ZMX_DIR_MODE` отклоняется до `chmod`. При custom `ZMX_DIR` он лишь создаёт directory и не меняет permissions. Если root fallback не нашёл home `SUDO_USER`, script сообщает error вместо использования `/root`.

## Ключевые символы

- `wrapperMarker`, `legacyWrapperMarkerV2`, `legacyWrapperV2`, `legacyWrapperV3`.
- `zmxWrapper`.

## Входы, выходы и побочные эффекты

Go function возвращает text script без I/O. Выполненный wrapper читает environment, может вызывать `readlink`, `getent`/`dscl`, создавать directory и `exec` adjacent `zmx.bin`.

## Инварианты и обработка ошибок

`ZMX_DIR` explicit value имеет высший приоритет и не получает `chmod`. Legacy wrappers используются lifecycle migration только при exact digest и recorded binary SHA256; foreign wrapper не перезаписывается. Failure symlink/home/directory/mode выводит error и не запускает binary в неверном namespace.

## Зависимости

Standard library `strings`; script contract используется `install.go` и проверяется на Linux/macOS-compatible POSIX behavior.

## Проверка

```sh
go test ./internal/gx -run TestWrapper
```
