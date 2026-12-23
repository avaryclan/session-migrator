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

Формат данных Claude не документирован и может измениться. Папка данных на macOS взята из отзывов пользователей: с настоящими сессиями на Mac перенос ещё не проверяли.

## Установка
**Приложение.** Скачайте его со страницы [релизов](https://github.com/avaryclan/session-migrator/releases): `SessionMigrator.exe` для Windows или `SessionMigrator-macos.zip` для macOS 13 и новее. Программы не подписаны сертификатом разработчика:
- Windows может предупредить о неизвестном издателе;
- macOS в первый раз не откроет приложение. Разрешите его в «Системных настройках», раздел «Конфиденциальность и безопасность».

**Плагин для Claude Code:**
```
claude plugin marketplace add avaryclan/session-migrator#plugin
claude plugin install session-migrator@session-migrator
```

Команда `/session-migrator:migrate-sessions` показывает учётные записи, спрашивает согласие и открывает отдельное окно. Окно ждёт закрытия Claude и выполняет перенос.

## Сборка
Нужен Go, в Windows также Git Bash, в macOS - Xcode Command Line Tools.
```sh
sh scripts/build-app.sh     # приложение, build/release
sh scripts/build-plugin.sh  # плагин, build/marketplace
sh scripts/smoke.sh         # проверка обоих на выдуманных данных
python scripts/pack-plugin.py  # архив плагина для загрузки в организацию
```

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

## Выпуск версии
1. Поменяйте `version` в `marketplace/plugins/session-migrator/.claude-plugin/plugin.json`.
2. Отправьте в `main` и поставьте тег с тем же номером: `git tag v0.1.0`, затем `git push origin v0.1.0`.

GitHub Actions проверит и соберёт всё для Windows и macOS, выложит релиз и обновит ветку `plugin`.
