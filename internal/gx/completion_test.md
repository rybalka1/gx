# completion_test.go

## Назначение

Проверяет completion endpoint и синтаксис выданных Bash/Zsh/Fish scripts.

## Защищаемые контракты

- local session подсказка корректно снимает effective prefix;
- remote completion не запускает SSH, а delimiter `--` прекращает подсказки;
- shell scripts проходят syntax check доступных shell.
- настоящий Zsh сохраняет границы аргументов, пустое текущее слово, labels с пробелами и delimiter при вызове completion endpoint.

`TestCompletionPreservesEmptyCurrentWord` проверяет trailing empty word для Bash и настоящего Fish completion. При отсутствии shell соответствующий subtest явно пропускается.

## Ключевые символы

- `TestCompletionUsesOnlyLocalData`.
- `TestCompletionScriptsParse`.
- `TestCompletionZshPreservesArguments`.

## Входы, выходы и побочные эффекты

Fake runner фиксирует process calls; shell scripts записываются во временные файлы и проверяются без изменения shell configuration пользователя.

## Инварианты и обработка ошибок

Tests не требуют remote host и отвергают любой вызов `ssh` во время TAB completion.

## Зависимости

`testing`, `os/exec`, временная filesystem и `fakeRunner`.

## Проверка

```sh
go test ./internal/gx -run TestCompletion
```
