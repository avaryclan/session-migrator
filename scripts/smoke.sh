#!/bin/sh
# Runs the plugin's program and the app on made-up data, never on real sessions.
# Run build-plugin.sh and build-app.sh first.
set -eu
cd "$(dirname "$0")/.."
cli=build/marketplace/plugins/session-migrator/tools/session-migrator
tmp=$(mktemp -d)
app_pid=
trap '[ -z "$app_pid" ] || kill "$app_pid" 2>/dev/null || true' EXIT

org=cccccccc-0000-4000-8000-000000000003
src=$tmp/sessions/aaaaaaaa-0000-4000-8000-000000000001/$org
dst=$tmp/sessions/bbbbbbbb-0000-4000-8000-000000000002/$org
mkdir -p "$src" "$dst" "$tmp/projects/p"
for n in 1 2 3; do
  id=00000000-0000-4000-8000-00000000000$n
  talk=00000000-0000-4000-9000-00000000000$n
  printf '{"sessionId":"local_%s","cliSessionId":"%s","title":"Проба %s","lastActivityAt":179000000000%s}' $id $talk $n $n > "$src/local_$id.json"
  echo talk > "$tmp/projects/p/$talk.jsonl"
done
export MIGRATOR_SESSIONS_ROOT="$tmp/sessions" MIGRATOR_TRANSCRIPTS_ROOT="$tmp/projects" MIGRATOR_BACKUP_ROOT="$tmp/backup"

expect() {
  got=$(ls "$dst" | wc -l | tr -d ' ')
  [ "$got" = "$1" ] || { echo "ОШИБКА: $2: карточек $got, ожидалось $1" >&2; exit 1; }
  echo "ok: $2"
}
wait_for() {
  for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
    [ "$(ls "$dst" | wc -l | tr -d ' ')" = "$1" ] && break
    sleep 1
  done
  expect "$1" "$2"
}
last_run() { sh "$cli" runs | head -1 | cut -d: -f1; }

sh "$cli" list
sh "$cli" migrate -from 1 -to 2; expect 0 "без согласия ничего не переносится"
sh "$cli" migrate -from 1 -to 2 -trial -yes; expect 1 "перенос одной сессии"
sh "$cli" undo "$(last_run)" -yes; expect 0 "отмена"
sh "$cli" migrate -from 1 -to 2 -yes; expect 3 "перенос всех"
for f in "$src"/*; do cmp "$f" "$dst/$(basename "$f")"; done
sh "$cli" undo "$(last_run)" -yes; expect 0 "отмена всех"
if out=$(sh "$cli" migrate -from 1 -to 2 -yes -window 2>&1); then
  wait_for 3 "перенос в отдельном окне"
else
  echo "$out"
  # GitHub's Windows runners forbid processes to leave the build job. Refusing
  # is then the right answer; the window itself has to be tested locally.
  case "${GITHUB_ACTIONS:-}-$(uname -s)-$out" in
  true-M*"не дала открыть окно отдельно"*) expect 0 "отказ без изменений (само окно здесь не проверено)" ;;
  *) echo "ОШИБКА: окно не открылось" >&2; exit 1 ;;
  esac
fi

case "$(uname -s)" in
Darwin) app=build/SessionMigrator.app/Contents/MacOS/SessionMigrator ;;
*) app=build/release/SessionMigrator.exe ;;
esac
"$app" & app_pid=$!
sleep 8
kill -0 $app_pid || { echo "ОШИБКА: приложение закрылось само" >&2; exit 1; }
echo "ok: приложение запускается"
