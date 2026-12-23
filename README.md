# Session Migrator

Переносит локальные сессии Claude Code из одной учётной записи в другую на том же компьютере. Неофициальный инструмент, не продукт Anthropic.

## Что делает
- Копирует карточки сессий; прежнюю учётную запись и переписку не меняет.
- Перед переносом сохраняет карточки обеих учётных записей и переписку выбранных сессий в `~/SessionMigrator`.
- Отменяет любой свой перенос: убирает скопированные карточки в резервную копию.
- Не работает, пока открыт Claude, и не копирует карточки в незнакомом формате.

## Чего не делает
- Не переносит чаты и проекты claude.ai, задачи по расписанию и группы боковой панели.
- Не переносит сессии между компьютерами.

Переписка у обеих учётных записей общая: удаление перенесённой сессии в Claude может удалить её и в прежней.

Формат данных Claude не документирован и может измениться. Папка данных на macOS взята из отзывов пользователей и на Mac ещё не проверена.

## Сборка (Windows, Go)
```powershell
go build -trimpath -tags desktop,production -ldflags "-s -w -H windowsgui" -o build/SessionMigrator.exe ./cmd/app
go build -trimpath -o build/session-migrator.exe ./cmd/session-migrator
```

## Плагин для Claude Code
```powershell
& "C:\Program Files\Git\bin\sh.exe" scripts/build-plugin.sh
```

Скрипт собирает в `build/marketplace` каталог с плагином и программами для Windows и macOS. Установка из него в сеансе Claude Code:

```
/plugin marketplace add ./build/marketplace
/plugin install session-migrator@session-migrator
```

Команда `/session-migrator:migrate-sessions` показывает учётные записи, спрашивает согласие и открывает отдельное окно. Окно ждёт закрытия Claude и выполняет перенос.

## Проверка
```powershell
go test ./...
```

Чтобы работать с копией данных, задайте `MIGRATOR_SESSIONS_ROOT`, `MIGRATOR_TRANSCRIPTS_ROOT` и `MIGRATOR_BACKUP_ROOT`. С ними же `go run -tags devserver ./cmd/app` открывает окно в браузере: http://127.0.0.1:34116.

## Устройство
- `internal/migrate` - поиск учётных записей, перенос, резервная копия, отмена
- `cmd/app` - приложение с окном (Wails)
- `cmd/session-migrator` - консольная версия, ее же использует плагин
- `marketplace` - плагин и каталог для установки, без программ
