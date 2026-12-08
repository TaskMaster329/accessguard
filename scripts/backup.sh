#!/usr/bin/env bash
set -euo pipefail
ROOT="${ACCESSGUARD_ROOT:-/opt/accessguard}"
STAMP=$(date -u +%Y%m%dT%H%M%SZ)
OUT="$ROOT/backups/accessguard-$STAMP.sql.gz"
mkdir -p "$ROOT/backups"
# shellcheck disable=SC1091
source "$ROOT/deploy/.env"
docker compose -f "$ROOT/deploy/docker-compose.yml" exec -T postgres \
  pg_dump -U "${POSTGRES_USER:-accessguard}" "${POSTGRES_DB:-accessguard}" | gzip > "$OUT"
echo "backup written: $OUT"
