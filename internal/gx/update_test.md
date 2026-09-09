# update_test.go

## Назначение

`update_test.go` проверяет cache cadence, failure isolation, version ordering и durable notices update checker.

## Защищаемые контракты

`TestUpdateCheckerNotifiesAtMostOncePerDay` ограничивает HTTP check daily cache. `TestUpdateCheckerDoesNotNotifyForCurrentRelease` исключает false positive. `TestUpdateCheckerNetworkFailureIsSilent` изолирует primary UX от failing API. `TestUpdateCheckerReportAlwaysRefreshes` разрешает `doctor` forced refresh. `TestUpdateCheckerCachedNoticeIgnoresDisk` запрещает notice из непроверенного JSON. `TestCompareVersions` фиксирует numeric version ordering. `TestRecordNoticeDeduplicatesAndRotates` проверяет durable dedup и size rotation.

## Ключевые символы

- `TestUpdateCheckerNotifiesAtMostOncePerDay`.
- `TestUpdateCheckerDoesNotNotifyForCurrentRelease`.
- `TestUpdateCheckerNetworkFailureIsSilent`.
- `TestUpdateCheckerCachedNoticeIgnoresDisk`.
- `TestCompareVersions`, `TestRecordNoticeDeduplicatesAndRotates`.
- `testUpdateChecker` — fixture с controllable server и clock.

## Входы, выходы и побочные эффекты

Tests используют local `httptest.Server`, temporary home/cache and explicit timestamps. Внешний GitHub API и реальный notices log не затрагиваются.

## Инварианты и обработка ошибок

New cache policy должен сохранить non-blocking attach. Version parsing/error tests не должны допускать malformed tag как update. Rotation fixture проверяет bounded log, поэтому не заменяйте её unbounded append.

## Зависимости

`updateChecker`, `recordNotice`, version helpers, `httptest`, `time`, `os` и `testing`.

## Проверка

```sh
go test ./internal/gx -run 'Test(UpdateChecker|CompareVersions|RecordNotice)'
```
