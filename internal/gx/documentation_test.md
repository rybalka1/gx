# documentation_test.go

## Назначение

`documentation_test.go` делает проверяемым repository-wide контракт: каждый Go source или test file имеет рядом regular Markdown-компаньон с тем же basename.

## Защищаемые контракты

`TestEveryGoFileHasMarkdownCompanion` находит repository root через свой source path, обходит каждый `.go` под ним и требует `strings.TrimSuffix(path, ".go") + ".md"`. Он включает `_test.go`, собственный checker, root-level и будущие generated/vendored Go-файлы. Из обхода исключаются только `.git`, `.idea`, `dist`, `bin`.

Missing path, directory или symlink вместо companion собираются как root-relative slash paths, сортируются и возвращаются одной ошибкой с exact prefix `Go documentation companions are missing or non-regular:`. Обратная проверка Markdown→Go намеренно отсутствует: `README.md`, DOX-документы и `zmx_help_ru.md` легитимно не имеют Go-пары.

## Ключевые символы

- `TestEveryGoFileHasMarkdownCompanion`.

## Входы, выходы и побочные эффекты

Тест читает repository tree через `filepath.WalkDir` и `os.Lstat`; files не создаются, не изменяются и не удаляются. При нарушениях output содержит все ожидаемые companion paths.

## Инварианты и обработка ошибок

`filepath.WalkDir` не следует symlinked directories; отдельный `Lstat` намеренно отклоняет symlink companion. Sorting обязателен для deterministic failure output. Новая directory exemption требует явного изменения этого файла, корневого DOX и обоснования policy.

## Зависимости

Standard library `io/fs`, `os`, `path/filepath`, `runtime`, `sort`, `strings`, `testing`.

## Проверка

```sh
printf 'package gx\n' > internal/gx/companion_probe.go
go test ./internal/gx
rm internal/gx/companion_probe.go
go test ./internal/gx
```

Первый запуск обязан назвать `internal/gx/companion_probe.md`, второй — пройти.
