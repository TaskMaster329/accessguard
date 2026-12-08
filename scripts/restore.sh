#!/usr/bin/env bash
set -euo pipefail
ROOT="${ACCESSGUARD_ROOT:-/opt/accessguard}"
FILE="${1:?usage: restore.sh <backup.sql.gz>}"
# shellcheck disable=SC1091
source "$ROOT/deploy/.env"
gunzip -c "$FILE" | docker compose -f "$ROOT/deploy/docker-compose.yml" exec -T postgres \
  psql -U "${POSTGRES_USER:-accessguard}" -d "${POSTGRES_DB:-accessguard}"
echo "restore complete"
