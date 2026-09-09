# update.go

## Назначение

`update.go` проверяет доступность более нового upstream `zmx` вне critical attach path, кэширует результат и делает notices видимыми после terminal restore.

## Реализованное поведение

`newUpdateChecker` настраивает pinned version, GitHub Releases API и daily cache. `notify` использует HTTP-подтверждённый latest; `cachedNotice` читает только in-memory `confirmed` после успешного fetch этого процесса и игнорирует содержимое `zmx-release.json`. `report` в `doctor` выполняет forced refresh. `latest` обновляет cache на диске и `confirmed`, сравнивает semantic numeric versions и игнорирует network failure для обычного notice path.

`recordNotice` пишет deduplicated notices в local log и ограничивает его размер `maxNoticeLogSize` с rotation.

## Ключевые символы

- `updateChecker`, `updateCache`, `githubRelease`.
- `newUpdateChecker`, `notify`, `cachedNotice`, `refreshInBackground`, `report`, `latest`.
- `recordNotice`, `compareVersions`, `versionParts`.

## Входы, выходы и побочные эффекты

Входы — pinned version, context, clock/cache paths и HTTP response. Output — English notice в writer. Side effects — asynchronous GitHub request, state cache и notices log в user state directory.

## Инварианты и обработка ошибок

Attach не ждёт HTTP. Daily cache ограничивает requests; current/equal release не создаёт notice. Disk cache не является источником attach notice: подмена `zmx-release.json` не печатает ложный latest. Invalid release/version/cache и network error не ломают primary command. Notice log deduplicates messages и не растёт неограниченно.

## Зависимости

`Config.ZMXVersion`, `net/http`, JSON, filesystem, time и `App` interactive lifecycle.

## Проверка

```sh
go test ./internal/gx -run 'Test(UpdateChecker|CompareVersions|RecordNotice)'
```
