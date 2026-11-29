#!/usr/bin/env bash
# restore.sh — loads a backup into a database.
#
#   ./restore.sh ~/backups/room-2026-11-29_0315.sql.gz              → into a TEST database (safe)
#   ./restore.sh ~/backups/room-2026-11-29_0315.sql.gz room         → into the REAL database
#
# Default target is "room_restore", so you can check a backup without touching real data.

set -euo pipefail
cd "$(dirname "$0")"

FILE="${1:?usage: ./restore.sh <backup.sql.gz> [database]}"
DB="${2:-room_restore}"

if [ "$DB" = "room" ]; then
	read -r -p "This REPLACES the live data in 'room'. Type yes to continue: " answer
	[ "$answer" = "yes" ] || { echo "cancelled"; exit 1; }
	docker compose stop app # nothing should write while we restore
fi

# Create the target database if it doesn't exist yet
docker compose exec -T postgres psql -U room -d postgres -tc \
	"SELECT 1 FROM pg_database WHERE datname = '$DB'" | grep -q 1 ||
	docker compose exec -T postgres createdb -U room "$DB"

gunzip -c "$FILE" | docker compose exec -T postgres psql -U room -d "$DB" -q -v ON_ERROR_STOP=1

if [ "$DB" = "room" ]; then
	docker compose start app
fi

echo "restored $FILE into database '$DB'"