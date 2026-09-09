# sshconfig.go

## Назначение

`sshconfig.go` редактирует один маркированный `gx` block в `~/.ssh/config`, сохраняя user-owned content вне блока и неизвестные directives внутри managed literal Host entries.

## Реализованное поведение

`ParseSSHConfig` делит file на prefix, managed hosts и suffix, запрещает multiple blocks, patterns и duplicate/multi-alias managed Host. `SSHConfigManager` загружает, рендерит и атомарно сохраняет конфигурацию под переносимой блокировкой файла через `mkdir`. `Add`, `Edit`, `Remove`, `List`, `Show` обеспечивают CLI operations. `Save` поддерживает idempotence, unified diff для `--dry-run`, backup с UTC timestamp и external-change check непосредственно перед real publish. Confirmation `--yes` нужна для destructive `Remove` и `--adopt`; `Add` и `Edit` пишут после backup без `--yes`.

Render помещает managed block перед исходными defaults и завершает его `# gx context reset` / `Host *`, поэтому managed values сохраняют OpenSSH priority. Parser понимает этот trailer. Все `IdentityFile` и их порядок переживают parsing, edit и adopt; явный `--identity` заменяет список одним key. Значения сериализуются по правилам OpenSSH: неизвестный escape сохраняет обратный слеш, пробел экранируется только вне кавычек, а `#` внутри аргумента остаётся частью значения.

`--adopt --yes` переносит единственный literal unmanaged Host в block. Extra comments/directives сохраняются. Adopt отклоняет `RemoteCommand`; уже существующая managed entry сохраняет эту директиву как непрозрачный пользовательский текст. `Add` и `Edit` отклоняют control characters в whitelisted fields (`HostName`, `User`, `Port`, `IdentityFile`, `ProxyJump`), включая embedded newline, чтобы значение не стало новой OpenSSH directive.

## Ключевые символы

- `SSHHostEntry`, `SSHHostFields`, `SSHConfigFile`, `SSHConfigManager`, `SSHWriteOptions`.
- `ParseSSHConfig`, `Render`, `Add`, `Edit`, `Remove`, `List`, `Show`, `Save`.
- `findUnmanagedLiteralHost`, `rejectRemoteCommand`, `validateSSHFields`, `validateSSHField`, `unifiedDiff`.

## Входы, выходы и побочные эффекты

Вход — SSH config bytes, host name, whitelisted fields и write options. Output — parsed/rendered content, changed flag, backup path или diff. Real save создаёт parent directory/file и backup; dry-run не пишет file.

## Инварианты и обработка ошибок

Unmanaged text не меняется молча. Host patterns, missing `HostName` для adopt/edit, duplicate literal unmanaged host и `RemoteCommand` при adopt — errors. Неоднозначные зависимые директивы после старого managed block приводят к отказу до записи. Control characters в managed field values отклоняются до Load/Save, в том числе на `--dry-run`. Render сохраняет order и nonstandard managed directives; Remove требует `--yes` перед write. Занятые или подозрительные каталоги блокировок не удаляются автоматически.

## Зависимости

Standard library filesystem, `time`, `strings`, `slices`; `App.runHost` предоставляет CLI parsing.

## Проверка

```sh
go test ./internal/gx -run 'Test(ParseSSHConfig|ParseManaged|SSHConfigManager|SplitSSHDirective)'
```
