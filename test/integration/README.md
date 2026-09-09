# Ubuntu integration tests

## Назначение

Docker harness проверяет реальный `gx` и pinned `zmx 0.8.1` в Ubuntu 24.04 с PTY, `sudo` и OpenSSH, не используя host sessions, SSH config или passwords.

## Покрываемое поведение

- bare `gx`, local `attach`, explicit session и first-free `z.user.N`;
- два Unix-пользователя с независимыми home и socket namespace;
- remote shorthand и `attach --host` через `sshd` к двум SSH users;
- local/remote `gx root` без number, readiness check attached client, интерактивный ввод тестового sudo password и automatic `ZMX_SESSION=z.root.N`;
- переход `gx root` из уже attached `z.user.N`, а затем reattach существующей root-session без нового `sudo`;
- user ownership всех entries в managed `ZMX_DIR` после root attach.
- enable, повторное включение, удаление и prompt-time обновление Bash/Zsh/Fish hooks, включая отключение повторных failed `print-env` calls.
- сохранение чужих Zsh/Fish prompt callbacks, exit status и tracked variables; Fish completion после пустого аргумента;
- обычный attach, reattach и внутренний switch с labels/command; ошибка labels оставляет терминал в исходной session;
- обновление `0.7.1 → 0.8.1` с живым daemon: неизменный PID, history, новая команда после reattach, resize и отключение повторных ошибок hooks всех трёх shells.

Image содержит только одноразовый test key и password `gxpass`. Нужный Ubuntu asset загружается командой `gx install` при сборке: проверяются pinned SHA256 archive и извлечённого `zmx`. Дальше user installs идут offline из скопированного verified cache.

Для upgrade отдельно загружается официальный fixture `0.7.1` с закреплёнными SHA256 archive и binary. В тестовом home он публикуется через rename, чтобы не перезаписывать inode работающего binary. Production pin остаётся `0.8.1`. Проверка resize использует `su --pty`, передающий изменение размера controlling terminal дочерней session.

Dockerfile и CI используют общий `setup.sh`. В CI Ubuntu 24.04 запускает harness непосредственно с artifact текущей build job, без Docker-in-Docker. В Docker builder используется Go 1.27.1. Эти сценарии подтверждают Linux/amd64 runtime; cross-build macOS не заменяет проверку на настоящем macOS.

## Запуск

```sh
docker build -f test/integration/Dockerfile -t gx-integration:ubuntu .
docker run --rm gx-integration:ubuntu
```

Успешный прогон завершается строкой `gx Ubuntu local/SSH multi-user integration: PASS`.

Сценарии auto-install начинают с отсутствующего zmx и используют verified offline cache. Harness ждёт shell prompt после установки, а каждый identity probe содержит уникальный nonce, чтобы history reattach не давала ложный PASS. Проверяются разные local/remote prefixes, prefix при root-переходе и labels/command при обычном attach и внутреннем switch; отмена sudo должна завершить bootstrap.
