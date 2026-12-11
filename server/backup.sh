#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
umask 077

BACKUP_DIR="${BACKUP_DIR:-./backups}"
KEEP_DAYS="${KEEP_DAYS:-7}"
services=(tuwunel telegram whatsapp)

mkdir -p "$BACKUP_DIR"
archive="$BACKUP_DIR/meld-$(date +%Y%m%d-%H%M%S).tar.gz"
partial="$BACKUP_DIR/.partial-$$.tmp"

cleanup() {
  rm -f "$partial"
  docker compose start "${services[@]}"
}
trap cleanup EXIT

docker compose stop "${services[@]}"
tar -czf "$partial" data
mv "$partial" "$archive"

find "$BACKUP_DIR" -maxdepth 1 -name 'meld-*.tar.gz' -mtime "+$KEEP_DAYS" -delete

echo "$archive $(du -h "$archive" | cut -f1)"
