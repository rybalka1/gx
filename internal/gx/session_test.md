# session_test.go

## Назначение

`session_test.go` проверяет validation SSH target, пропущенное имя для auto selection и first-gap numbered naming.

## Защищаемые контракты

`TestResolveSessionRejectsSSHOptionAsHost`, `TestResolveSessionRejectsSCPStyleHost` и `TestResolveSessionRejectsControlCharacterHost` не допускают `-`-options, colon syntax и control characters. `TestResolveSessionExplicit` проверяет literal host/session, а missing session остаётся пустой независимо от FQDN. `TestResolveSessionRejectsEmptySession` защищает trim validation. `TestNextNumberedSessionUsesFirstExactGap` проверяет независимые `z.user.`/`z.root.` prefixes и игнорирование похожих имён. `TestSessionSelectionUsesTargetPrefix` фиксирует remote effective prefix: в script остаётся logical suffix целевого host, без локального prefix и без заранее склеенного full name. `TestSwitchPreparesCommandAndStopsOnLabelFailure` защищает command/labels при internal switch.

## Ключевые символы

- Все `TestResolveSession…`.
- `TestNextNumberedSessionUsesFirstExactGap`.
- `TestSessionPreflightPreservesMetadataLikeNames` — имена, похожие на служебные поля, сохраняются и не меняют prefix/current session.

## Входы, выходы и побочные эффекты

Тесты вызывают parsing/naming helpers и preflight через fake Runner. Проверка внутреннего switch создаёт временный тестовый zmx и запускает локальный shell; сеть и пользовательские сессии не затрагиваются.

## Инварианты и обработка ошибок

Host alias — единый разрешённый transport identifier. Не добавляйте implicit parsing FQDN/prefix или SCP path. Auto naming учитывает только exact positive integer suffix.

## Зависимости

`ResolveSession`, `SessionTarget`, `nextNumberedSession`, `testing`.

## Проверка

```sh
go test ./internal/gx -run 'TestResolveSession|TestNextNumberedSession'
```
