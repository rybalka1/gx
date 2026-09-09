# help_ru.go

## Назначение

`help_ru.go` загружает встроенную русскую пользовательскую справку и выбирает её разделы для `gx guide [section]`.

## Реализованное поведение

Directive `//go:embed zmx_help_ru.md` сохраняет product manual в `helpRU`. `russianHelp` нормализует section, раскрывает aliases (`ssh`, `host`, `команды`, `attach`, `print-env`, `nested` и другие), возвращает полный manual при пустом input либо exact top-level `##` section с завершающим newline.

`zmx_help_ru.md` — embedded пользовательское содержимое с отдельным lifecycle (перевод pinned `zmx` плюс граница `gx`). Этот файл — технический companion Go loader и не должен дублировать текст manual. Установка самого `gx` остаётся в repository `README.md`.

Aliases `gx`, `root`, `doctor` и `list` открывают команды companion, root-сессии и диагностику. Guide различает атомарность обычного attach и двухшаговое применение labels при внутреннем switch.

## Ключевые символы

- `helpRU` — embedded manual.
- `russianHelp` — selector полного manual или section.

## Входы, выходы и побочные эффекты

Вход — строка section. Выход — immutable string manual/section. Filesystem и network side effects отсутствуют: asset встраивается во время Go build.

## Инварианты и обработка ошибок

Match section выполняется после lower-case и trim. Alias должен указывать на существующий заголовок `##`; неизвестный section возвращает русскую ошибку. Не изменяйте aliases или format headings manual без обновления tests. `print-env` и `nested` ведут к разделам изменений pinned `zmx 0.8.1`.

## Зависимости

`embed`, `errors`, `strings` и data asset `zmx_help_ru.md`; вызывается `App.Run`.

## Проверка

```sh
go test ./internal/gx -run 'TestRussianManualMatchesPinnedZMXCommands|TestRussianHelpSections'
go run ./cmd/gx guide команды
```
