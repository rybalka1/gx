# cache.go

## Назначение

`cache.go` реализует persistent content-addressed cache проверенных pinned `zmx` assets. Он даёт offline hit без HTTP и безопасно координирует download, publication и clear между процессами.

## Реализованное поведение

`NewAssetCache` выбирает `<UserCacheDir>/gx/zmx` либо явно переданный root. Nil HTTP client получает `Timeout` 60s, а не `http.DefaultClient`. `Binary` вычисляет entry по version, `Platform` и archive SHA256, сначала валидирует существующие archive, binary и `verified.json` против pinned archive и binary SHA256 из `Asset`, затем при miss скачивает archive, извлекает `zmx`, сверяет оба checksum и atomically публикует entry. `Clear(ctx, keepVersion)` удаляет версии, кроме optional `keepVersion`, и ждёт operation lock с тем же context.

Directories cache — `0700`, archive и `verified.json` — `0600`. Извлечённый `zmx` остаётся executable `0755`. Per-entry lock на `flock` предотвращает повторный download; global cache lock синхронизирует clear с active publication. Download ограничен `maxAssetArchiveSize`, проверяет HTTP status и SHA256 до publish.

## Ключевые символы

- `AssetCache`, `NewAssetCache`, `Path`, `Clear`, `Binary`.
- `cacheVerification`, `validateCacheEntry`, `pinnedSHA256`, `verifyFileSHA256`, `fileSHA256`.
- `acquireCacheLock` — отменяемое ожидание file lock.

## Входы, выходы и побочные эффекты

Вход — pinned `Asset`, platform, version, context и режим `offline`. Выход `Binary` — путь к verified executable. `Clear` принимает context для отмены ожидания lock. Компонент создаёт directories, locks, temporary entries и final cache files; HTTP используется только при cache miss вне offline mode.

## Инварианты и обработка ошибок

Final entry появляется только после проверки archive и binary против pinned SHA256 из `Asset`, а не против самоподписанного `verified.json`. Corrupt metadata, path traversal, checksum mismatch и tampered binary не считаются hit. Offline miss возвращает понятную ошибку без запроса. Context cancellation прекращает ожидание lock; interrupted download не оставляет valid final entry.

## Зависимости

`Config`/`Asset`/`Platform`, `extractZMX`, `net/http`, SHA256, JSON, filesystem и Unix `flock`.

## Проверка

```sh
go test ./internal/gx -run 'TestAssetCache|TestCacheLockWaitCanBeCancelled'
```
