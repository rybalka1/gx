# cache_test.go

## Назначение

`cache_test.go` защищает integrity, offline behavior и concurrency protocol asset cache.

## Защищаемые контракты

`TestAssetCacheMissThenValidatedHit` доказывает HTTP только на miss и validated hit без request. `TestAssetCacheChecksumMismatchLeavesNoFinalEntry`, `TestAssetCacheRejectsInvalidPathAndMetadata`, `TestAssetCacheTamperedBinaryRedownloaded`, `TestAssetCacheTamperedBinaryAndMetadataRejected`, `TestAssetCacheExtractedBinaryPinMismatchLeavesNoFinalEntry` и `TestAssetCacheOldMetadataInvalid` защищают validation и clean failure, включая coordinated tamper binary+`verified.json`. `TestAssetCacheOfflineHitAndMiss` запрещает HTTP при offline miss.

`TestAssetCacheConcurrentMissDownloadsOnce`, `TestAssetCacheClearWaitsForDownload` и `TestCacheLockWaitCanBeCancelled` фиксируют locks/ordering. `TestAssetCacheClearKeep` проверяет selective version retention. `TestAssetCacheClearRespectsContext` отменяет Clear на lock wait. `TestNewAssetCacheNilClientUsesTimeout` и `TestAssetCacheEntryPermissions` фиксируют HTTP timeout и права `0700`/`0600`/`0755`.

## Ключевые символы

- `testZMXArchive` — создаёт in-memory gzip tar с `zmx` для HTTP fixtures.
- `testSHA256` — вычисляет expected checksum.
- `testPinnedAsset` — fixture с archive SHA256 и binary SHA256.

## Входы, выходы и побочные эффекты

Tests используют `t.TempDir`, local `httptest.Server`, atomics и channels. Network requests не выходят за локальный test server; user cache не затрагивается.

## Инварианты и обработка ошибок

Каждый test проверяет, что invalid data не становится final entry. Concurrency tests must not hang: blocked download получает release, lock wait получает cancellation. Fixtures должны содержать exact regular `zmx`, чтобы не маскировать extractor behavior.

## Зависимости

`AssetCache`, `Asset`, `Platform`, archive/gzip helpers, `httptest`, `sync/atomic` и filesystem.

## Проверка

```sh
go test ./internal/gx -run 'TestAssetCache|TestCacheLockWaitCanBeCancelled'
```
