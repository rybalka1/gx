# wrapper_test.go

## Назначение

`wrapper_test.go` исполняет generated POSIX wrapper в isolated environment и проверяет user-owned namespace contract на Linux/macOS paths.

## Защищаемые контракты

`TestWrapperDoesNotChmodCustomZMXDir` защищает explicit `ZMX_DIR`. `TestWrapperDirectoryMode` проверяет default, custom и invalid `ZMX_DIR_MODE`. `TestWrapperResolvesAdjacentBinaryThroughSymlinks` проверяет absolute/relative symlink resolution. `TestWrapperPrefersZMXHomeOverRootHOME` фиксирует precedence. `TestWrapperResolvesSudoUserHomeWithGetent` и `TestWrapperResolvesSudoUserHomeWithDSCL` проверяют оба lookup path. `TestWrapperRefusesUnresolvedSudoUserHome` запрещает fallback к `/root`.

## Ключевые символы

- Все `TestWrapper…`.
- `writeTestWrapper` — materializes wrapper и test `zmx.bin`.
- `writeWrapperTools` — controlled `getent`/`dscl` fixtures.
- `runTestWrapper` — isolated environment executor.

## Входы, выходы и побочные эффекты

Tests создают temporary binaries, symlinks, directories и helper commands. Local subprocess запускает only generated script with fake `zmx.bin`; actual user environment и sudo не затрагиваются.

## Инварианты и обработка ошибок

Environment isolation фильтрует `HOME`, `PATH`, `SUDO_USER`, `ZMX_DIR`, `ZMX_HOME`, чтобы host state не маскировал bug. New wrapper branch требует execution test, не только text assertion.

## Зависимости

`zmxWrapper`, `wrapperMarker`, standard filesystem/process packages и POSIX `sh` semantics.

## Проверка

```sh
go test ./internal/gx -run TestWrapper
```
