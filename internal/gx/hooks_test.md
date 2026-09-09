# hooks_test.go

## Назначение

Проверяет lifecycle hooks и их поведение в доступных Bash, Zsh и Fish.

## Защищаемые контракты

- hook сохраняет предшествующий exit status, очищает obsolete variable и не повторяет failed `print-env` для той же session;
- смена session и повторный source вновь разрешают запрос;
- `configure` делает backup, dry-run не пишет rc-file, enable идемпотентен, а modified block не удаляется;
- Bash сохраняет существующий scalar и array `PROMPT_COMMAND`.

`TestOtherShellHooksPreserveExistingCallbacks` проверяет сохранение сторонних Zsh/Fish callbacks после повторного sourcing.

## Ключевые символы

- `TestEnvHooksPreserveStatusAndDisableFailedSession`.
- `TestConfigureHookLifecycleAndDryRun`.
- `TestBashHookPreservesExistingPromptCommands`.

## Входы, выходы и побочные эффекты

Тесты используют temporary `HOME`, fake zmx и subprocess shells. Когда test process работает как root, shell-runtime cases пропускаются: production hooks намеренно не выполняются для root.

## Инварианты и обработка ошибок

Удалённый host, реальный daemon и network не требуются; тесты не меняют реальный user rc-file.

## Зависимости

`testing`, `os/exec`, temporary filesystem, `OSRunner` и lifecycle helpers.

## Проверка

```sh
go test ./internal/gx -run 'Test(EnvHooks|ConfigureHook|BashHook)'
```
