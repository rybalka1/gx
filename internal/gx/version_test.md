# version_test.go

## Назначение

`version_test.go` проверяет, что константа релиза `gx` совпадает с Git-тегом, когда тест выполняется в tag pipeline.

## Защищаемые контракты

`TestGXVersionMatchesReleaseTag` сравнивает `GXVersion` с `CI_COMMIT_TAG`. Вне tag job переменная пуста, и тест пропускается. GitHub Actions передаёт ей `github.ref_name` только для тега. Несовпадение — ошибка: binary не должен печатать чужой semver.

## Ключевые символы

- `TestGXVersionMatchesReleaseTag`.

## Входы, выходы и побочные эффекты

Читает `os.Getenv("CI_COMMIT_TAG")`. Filesystem и network не используются.

## Инварианты и обработка ошибок

Пустой tag не считается успешной сверкой. Нельзя soft-fail на mismatch: release job обязан упасть.

## Зависимости

`GXVersion`, `os`, `testing`.

## Проверка

```sh
CI_COMMIT_TAG=v0.0.0 go test ./internal/gx -run TestGXVersionMatchesReleaseTag
CI_COMMIT_TAG="$GX" go test ./internal/gx -run TestGXVersionMatchesReleaseTag
```

Первый запуск обязан упасть, если `GXVersion` не `v0.0.0`. Второй — пройти при `GX` равном константе. Без переменной тест skip.
