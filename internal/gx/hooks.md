# hooks.go

## Назначение

`hooks.go` устанавливает и снимает явные Bash, Zsh и Fish hooks, которые обновляют client environment внутри interactive user zmx-session.

## Реализованное поведение

`envHook` создаёт POSIX-eval hook для Bash/Zsh через `print-env -s` и Fish hook, разбирающий обычный формат `KEY=VALUE`/`-KEY`. Hooks сохраняют status предыдущей команды, отключаются для текущей namespace/session после первой неудачи и снова включаются при смене session либо повторном source.

`configureWithOptions` обрабатывает `--shell`, `--env-hook`, `--remove-env-hook` и `--dry-run`. Для выбранного rc-file он читает regular file через `Installer`, строит local plan и атомарно публикует его после backup. Bash использует `.bashrc`, Zsh — `${ZDOTDIR:-$HOME}/.zshrc`, Fish — `${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/gx-env.fish`.

## Ключевые символы

- `configureOptions`, `envHook`, `hookPathScript`, `planHook`.
- `Companion.configureWithOptions`.

## Входы, выходы и побочные эффекты

Входы — context, host и configure options. Inspect/publish для remote host проходят через `Installer`; `--dry-run` выводит unified diff wrapper/hook без записи. Real publish создаёт backup выбранного rc-file.

## Инварианты и обработка ошибок

Root rc-files, symlinks и nonregular rc-files не меняются. Hooks вызывают установленный zmx, а не gx. Modified managed block не удаляется; повторное включение неизменённого block идемпотентно. `--env-hook` и `--remove-env-hook` взаимоисключающие.

## Зависимости

`Installer`, lifecycle lock и wrapper ownership из `install.go`, `unifiedDiff`, `shellQuote`, `bytes` и standard library.

## Проверка

```sh
go test ./internal/gx -run 'Test(EnvHooks|ConfigureHook|BashHook)'
```
