# install.go

## Назначение

`install.go` объединяет verified asset cache, local/remote `Installer` и managed state в lifecycle API `Companion`, а также реализует secure attach missing-signal.

## Реализованное поведение

`NewCompanion` определяет user home и строит lifecycle service. `Install`, `Configure` и `Uninstall` сначала берут portable POSIX `mkdir` lock с owner token на target host. `Install` получает pinned binary из cache, проверяет ownership текущей установки и перед version-changing publication проверяет отсутствие live sessions. При живых sessions замена client binary отклоняется, потому что `zmx 1.x` требует совпадения версий client и daemon; ошибка перечисляет имена из `zmx list --short`. После безопасной проверки публикуются binary, wrapper и state с rollback при publish failure. `Configure` публикует wrapper только при допустимом managed состоянии; `Uninstall` удаляет лишь неизменённые managed files.

Публикация отдельно учитывает создание backup и замену каждого файла: сбой до backups не удаляет исходные файлы. State публикуется атомарно с SHA256 binary и wrapper. Старый двухполевой state принимается только при точном совпадении wrapper с известным вариантом v2/v3/current; marker сам по себе не доказывает ownership. При ошибке восстановления backup сохраняется, а его путь выводится пользователю.

`Version`, `List`, `Kill` и `Doctor` делегируют один local или remote command. `Attach` сохраняет captured remote `ssh -tt` fast path для explicit session: передаёт trailing command, создаёт случайный marker и возвращает `errZMXMissing` только при marker вместе с exit code `127`.

`attachInteractive` запускает known-installed local/remote attach через прямой `Runner.Run`, чтобы process сохранил terminal streams. Долгоживущий client получает логическое имя и сохраняет `ZMX_SESSION_PREFIX`: daemon и shell сессии наследуют его, а `zmx` добавляет prefix один раз. Вызов из уже открытой session передаёт то же логическое имя и очищает prefix только у этого короткого процесса. Иначе `zmx 1.0.2` при switch снова вызывает `getSeshName` и удваивает prefix; полное имя при очищенном prefix сюда не подставляется, потому что внешний client ещё держит prefix и добавит его сам. Удалённый script делает ту же развилку по окружению целевого shell и не подставляет локальный prefix. `prepareSwitchScript` выполняется раньше и вызывает `zmx run`/`zmx set` с логическим именем, пока prefix в shell ещё установлен. Для перехода из already attached session он создаёт missing target через public `zmx run -d`, применяет labels через `zmx set` и только затем передаёт terminal upstream. При direct exit `127` он повторно проверяет installation marker-protected short-name probe и не устанавливает zmx по одному exit code.

## Ключевые символы

- `Companion`, `NewCompanion`, `Install`, `Configure`, `Uninstall`.
- `Version`, `List`, `Kill`, `Doctor`, `Attach`.
- `attachInteractive`, `localZMXAttach`, `prepareSwitchScript`, `ensureNoLiveSessionsBeforeVersionChange`, `exitCode`, `errZMXMissing`, `isMissingZMX`, `newMissingMarker`, `ownership`, `publicationScript`, `acquireLifecycleLock`.

## Входы, выходы и побочные эффекты

Входы — context, host, `Config`, cache, `Runner`, session target и command. Side effects — cache read, local/remote shell, managed files в `$HOME/.local/bin` и state в `$HOME/.local/state/gx`. Streams передаются Runner.

## Инварианты и обработка ошибок

Unmanaged binary/wrapper, including broken user symlinks, и user-replaced managed binary защищены от overwrite/remove без explicit `--force` там, где он предусмотрен. `--force` не обходит запрет на version-changing upgrade при live sessions. State связывает managed SHA256 с фактическими binary и wrapper. Missing marker не доверяется без exact exit code и фактического child stderr; direct attach подтверждает `127` отдельным trusted probe. Другие SSH/auth/network errors не инициируют install. Interactive path не читает password и не использует `sudo -S`.

## Зависимости

`Installer`, `AssetCache`, `Config`, `Runner`, wrapper generation, session helpers, SHA256 и standard library process/filesystem primitives.

## Проверка

```sh
go test ./internal/gx -run 'Test(RemoteInstall|Install|Uninstall|Configure|Doctor|SessionCommands)'
```
