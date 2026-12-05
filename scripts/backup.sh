#!/usr/bin/env bash
# Backs up the database and the uploads folder, and deletes backups older than KEEP_DAYS.
#
#   DATABASE_URL="postgres://user:pass@localhost:5432/school_db?sslmode=disable" ./scripts/backup.sh
#
# Optional: BACKUP_DIR (default ./backups), UPLOADS_DIR (default ./uploads), KEEP_DAYS (default 14).
# Run it from cron, for example every night at 02:00:   0 2 * * * cd /path/to/app && ./scripts/backup.sh
set -euo pipefail

: "${DATABASE_URL:?set DATABASE_URL}"
BACKUP_DIR="${BACKUP_DIR:-./backups}"
UPLOADS_DIR="${UPLOADS_DIR:-./uploads}"
KEEP_DAYS="${KEEP_DAYS:-14}"
STAMP="$(date +%Y%m%d-%H%M%S)"

mkdir -p "$BACKUP_DIR"

pg_dump "$DATABASE_URL" | gzip > "$BACKUP_DIR/db-$STAMP.sql.gz"
echo "database  -> $BACKUP_DIR/db-$STAMP.sql.gz"

if [ -d "$UPLOADS_DIR" ]; then
  tar -czf "$BACKUP_DIR/uploads-$STAMP.tar.gz" -C "$(dirname "$UPLOADS_DIR")" "$(basename "$UPLOADS_DIR")"
  echo "uploads   -> $BACKUP_DIR/uploads-$STAMP.tar.gz"
fi

find "$BACKUP_DIR" -type f \( -name 'db-*.sql.gz' -o -name 'uploads-*.tar.gz' \) -mtime +"$KEEP_DAYS" -delete
echo "removed backups older than $KEEP_DAYS days"
