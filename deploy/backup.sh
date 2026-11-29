#!/usr/bin/env bash
# backup.sh — dumps the database to a compressed file and keeps the last 7 days.
#
#   ./backup.sh                      run by hand
#   crontab: 15 3 * * * ~/room-dashboard/deploy/backup.sh >> ~/backups/backup.log 2>&1
#
# Restore a backup with ./restore.sh <file>.

set -euo pipefail # stop on any error, including inside a pipe (pg_dump | gzip)

cd "$(dirname "$0")" # run from the deploy/ folder, wherever it's called from

BACKUP_DIR="${BACKUP_DIR:-$HOME/backups}"
KEEP_DAYS=7

mkdir -p "$BACKUP_DIR"
FILE="$BACKUP_DIR/room-$(date +%Y-%m-%d_%H%M).sql.gz"

# pg_dump runs INSIDE the postgres container; the output streams out and gets compressed.
# Write to a .tmp file first, so a failed backup never looks like a good one.
docker compose exec -T postgres pg_dump -U room --clean --if-exists room | gzip > "$FILE.tmp"
mv "$FILE.tmp" "$FILE"

# Delete backups older than KEEP_DAYS
find "$BACKUP_DIR" -name 'room-*.sql.gz' -mtime +"$KEEP_DAYS" -delete

echo "$(date '+%F %T') backup ok: $FILE ($(du -h "$FILE" | cut -f1))"