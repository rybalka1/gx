# doctor.go

## Назначение

`doctor.go` дополняет базовую проверку `Companion.Doctor` сведениями о runtime namespace, hooks и lifecycle lock.

## Реализованное поведение

`doctorDetails` выводит effective socket и log directories, числовые ownership/mode существующего socket directory, наличие lifecycle и SSH config locks с owner token, состояния Bash/Zsh/Fish hooks (installed, modified, absent либо неподдерживаемый тип файла). С `--sessions` он получает short list и проверяет `print-env` у каждой live session в рамках общего трёхсекундного deadline.

Timeout или ошибка `print-env` обозначают недоступную capability данной session, а не версию daemon.

## Ключевые символы

- `Companion.doctorDetails`.
- `Companion.doctorHook` — сравнение managed hook с точным штатным содержимым.

## Входы, выходы и побочные эффекты

Входы — context, optional SSH host и признак checks. Команды проходят через `Installer`; результат печатается в configured stdout. Files и sessions не изменяются.

## Инварианты и обработка ошибок

Socket path соблюдает precedence `ZMX_DIR`, затем `ZMX_HOME`, затем `$HOME`. Общий deadline не продлевается на каждую session. Ошибки базовой диагностики и чтения списка возвращаются caller; исчерпание бюджета списка выводится как недоступность возможностей, без предположения о версии daemon. Наличие неизменённого hook не доказывает его активацию в уже работающей shell.

## Зависимости

`Installer`, `Companion.shortSessionNames`, `hookPathScript`, `shellQuote`, `context` и `time` из standard library.

## Проверка

```sh
go test ./internal/gx -run 'Test.*Doctor'
```
