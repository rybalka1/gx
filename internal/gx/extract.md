# extract.go

## Назначение

`extract.go` безопасно извлекает единственный ожидаемый executable `zmx` из gzip-compressed tar archive до его publication в cache.

## Реализованное поведение

`extractZMX` открывает archive, проходит tar entries и принимает ровно один entry с exact name `zmx` и type `tar.TypeReg`. Содержимое записывается с mode `0755` и ограничивается `maxZMXBinarySize` в 64 MiB.

## Ключевые символы

- `maxZMXBinarySize` — верхняя граница извлекаемого binary.
- `extractZMX` — проверяющий extractor.

## Входы, выходы и побочные эффекты

Входы — путь archive и destination binary. Функция создаёт либо truncates destination file только для допустимого entry; I/O errors возвращаются вызывающему cache layer.

## Инварианты и обработка ошибок

Отсутствующий `zmx`, duplicate entry, directory/symlink вместо regular file, malformed gzip/tar или превышение limit — ошибки. Paths других entries не интерпретируются и не извлекаются, поэтому archive не может записать произвольный путь.

## Зависимости

Standard library `archive/tar`, `compress/gzip`, `io` и `os`; вызывается `AssetCache.Binary`.

## Проверка

```sh
go test ./internal/gx -run TestExtractZMXRequiresExactRegularEntry
```
