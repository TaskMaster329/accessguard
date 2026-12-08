#!/usr/bin/env bash
# Host-side updater triggered when data/update.requested appears.
# Pattern adapted from WEBA / Browser-Gateway (no Docker socket from API).
set -euo pipefail

ROOT="${AG_INSTALL_DIR:-/opt/accessguard}"
MARKER="${ROOT}/data/update.requested"
PROGRESS="${ROOT}/data/update.progress"
LOG="${ROOT}/data/update.log"
BACKUP_DIR="${ROOT}/backups"
DEPLOY="${ROOT}/deploy"
AG_PORT="${AG_PORT:-443}"

mkdir -p "$ROOT/data" "$BACKUP_DIR"
# API runs as nobody (65534); keep data writable for update.requested / progress.
chown -R 65534:65534 "$ROOT/data" "$BACKUP_DIR" 2>/dev/null || true
chmod 0775 "$ROOT/data" "$BACKUP_DIR" 2>/dev/null || true
exec >>"$LOG" 2>&1

fix_script_perms() {
  if [[ -x "$ROOT/scripts/fix-perms.sh" ]] || [[ -f "$ROOT/scripts/fix-perms.sh" ]]; then
    bash "$ROOT/scripts/fix-perms.sh" || true
    return 0
  fi
  local dir="${1:-$ROOT/scripts}"
  if [[ -d "$dir" ]]; then
    chmod a+x "$dir"/*.sh 2>/dev/null || true
    echo "script_perms=fixed under ${dir}"
  fi
  chown -R 65534:65534 "$ROOT/data" "$BACKUP_DIR" 2>/dev/null || true
  chmod 0775 "$ROOT/data" "$BACKUP_DIR" 2>/dev/null || true
}

refresh_systemd_units() {
  local unit_src="${ROOT}/packaging/systemd"
  [[ -d "$unit_src" ]] || return 0
  install -m 0644 "${unit_src}/accessguard.service" /etc/systemd/system/accessguard.service
  install -m 0644 "${unit_src}/accessguard-update.service" /etc/systemd/system/accessguard-update.service
  install -m 0644 "${unit_src}/accessguard-update.path" /etc/systemd/system/accessguard-update.path
  if [[ "$ROOT" != "/opt/accessguard" ]]; then
    sed -i "s|/opt/accessguard|${ROOT}|g" /etc/systemd/system/accessguard.service
    sed -i "s|/opt/accessguard|${ROOT}|g" /etc/systemd/system/accessguard-update.service
    sed -i "s|/opt/accessguard|${ROOT}|g" /etc/systemd/system/accessguard-update.path
  fi
  systemctl daemon-reload || true
  systemctl enable --now accessguard-update.path >/dev/null 2>&1 || true
  echo "systemd_units=refreshed"
}

STEPS_JSON='[{"id":"queued","title":"Очередь","desc":"Маркер update.requested, ждём systemd"},{"id":"backup","title":"Бэкап","desc":"Дамп PostgreSQL в backups/"},{"id":"fetch","title":"Код","desc":"git fetch / checkout релиза"},{"id":"build","title":"Сборка","desc":"docker compose build"},{"id":"tls","title":"TLS","desc":"Проверка сертификата nginx"},{"id":"restart","title":"Рестарт","desc":"Перезапуск accessguard.service"},{"id":"health","title":"Health","desc":"Проверка /api/health"},{"id":"complete","title":"Готово","desc":"Обновление завершено"}]'

set_progress() {
  local pct="$1" phase="$2" msg="$3"
  local ts step=1
  ts="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  case "$phase" in
    queued|hard) step=1 ;;
    backup) step=2 ;;
    fetch|prepare) step=3 ;;
    build) step=4 ;;
    tls) step=5 ;;
    restart) step=6 ;;
    health|rollback) step=7 ;;
    complete) step=8 ;;
    *) step=1 ;;
  esac
  # Escape message for JSON
  local esc
  esc="$(printf '%s' "$msg" | sed 's/\\/\\\\/g; s/"/\\"/g')"
  printf '{"percent":%s,"phase":"%s","message":"%s","step":%s,"steps":%s,"updatedAt":"%s","done":false}\n' \
    "$pct" "$phase" "$esc" "$step" "$STEPS_JSON" "$ts" > "$PROGRESS"
  chown 65534:65534 "$PROGRESS" 2>/dev/null || true
  echo "[progress] ${pct}% ${phase}: ${msg}"
}

cleanup() {
  local ec=$?
  rm -f "$MARKER"
  local ts
  ts="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  if [[ $ec -eq 0 ]]; then
    printf '{"percent":100,"phase":"complete","message":"Update finished","step":8,"steps":%s,"updatedAt":"%s","done":true}\n' \
      "$STEPS_JSON" "$ts" > "$PROGRESS"
  else
    printf '{"percent":0,"phase":"failed","message":"Update failed (exit %s) — see data/update.log","step":0,"steps":%s,"updatedAt":"%s","done":true,"error":"exit %s"}\n' \
      "$ec" "$STEPS_JSON" "$ts" "$ec" > "$PROGRESS"
  fi
  chown 65534:65534 "$PROGRESS" 2>/dev/null || true
  echo "==== $(date -Is) update finished exit=${ec} ===="
  exit "$ec"
}
trap cleanup EXIT

echo "==== $(date -Is) update start ===="
set_progress 5 queued "Host apply started"

TARGET_VERSION=""
HARD_MODE=0
if [[ -f "$MARKER" ]]; then
  TARGET_VERSION="$(awk -F= '/^toVersion=/{print $2; exit}' "$MARKER" | tr -d '\r')"
  MODE_RAW="$(awk -F= '/^mode=/{print $2; exit}' "$MARKER" | tr -d '\r')"
  HARD_RAW="$(awk -F= '/^hard=/{print $2; exit}' "$MARKER" | tr -d '\r')"
  if [[ "${MODE_RAW}" == "hard" || "${HARD_RAW}" == "1" || "${HARD_RAW}" == "true" ]]; then
    HARD_MODE=1
  fi
fi
TARGET_VERSION="${TARGET_VERSION#v}"
echo "target_version=${TARGET_VERSION:-unknown} hard_mode=${HARD_MODE}"

cd "$ROOT"
stamp="$(date -u +%Y%m%dT%H%M%SZ)"
DUMP="${BACKUP_DIR}/pg_${stamp}.sql"

set_progress 15 backup "Creating PostgreSQL backup"
cd "$DEPLOY"
set -a
# shellcheck source=/dev/null
source .env
set +a
AG_PORT="${AG_PORT:-443}"
docker compose --env-file .env exec -T postgres \
  pg_dump -U "${POSTGRES_USER:-accessguard}" "${POSTGRES_DB:-accessguard}" > "$DUMP"

if [[ "$HARD_MODE" -eq 1 ]]; then
  rm -f "$PROGRESS"
  set_progress 0 hard "Hard update: cleared previous stuck progress"
  set_progress 28 prepare "Hard update: reset --hard, clean, build --no-cache"
fi

set_progress 30 fetch "Fetching release sources"
if [[ -d "$ROOT/.git" ]]; then
  git -C "$ROOT" fetch --tags --force origin
  git -C "$ROOT" fetch --depth 1 origin main || true
  git -C "$ROOT" reset --hard HEAD || true
  git -C "$ROOT" merge --abort >/dev/null 2>&1 || true
  git -C "$ROOT" rebase --abort >/dev/null 2>&1 || true
  git -C "$ROOT" clean -fd \
    -e data \
    -e backups \
    -e deploy/.env \
    -e deploy/certs \
    -e deploy/docker-compose.override.yml \
    || true

  CHECKOUT_REF=""
  if [[ -n "$TARGET_VERSION" ]] && git -C "$ROOT" rev-parse "v${TARGET_VERSION}" >/dev/null 2>&1; then
    CHECKOUT_REF="v${TARGET_VERSION}"
  elif [[ -n "$TARGET_VERSION" ]] && git -C "$ROOT" rev-parse "${TARGET_VERSION}" >/dev/null 2>&1; then
    CHECKOUT_REF="${TARGET_VERSION}"
  fi

  if [[ -n "$CHECKOUT_REF" ]]; then
    git -C "$ROOT" checkout -f -q "$CHECKOUT_REF"
    git -C "$ROOT" reset --hard "$CHECKOUT_REF"
    echo "checkout=${CHECKOUT_REF}"
  else
    git -C "$ROOT" checkout -f -q FETCH_HEAD || git -C "$ROOT" checkout -q FETCH_HEAD
    git -C "$ROOT" reset --hard HEAD
    echo "checkout=$(git -C "$ROOT" rev-parse HEAD) (tag missing, used main tip)"
  fi
else
  echo "WARN: no .git under ${ROOT}; rebuilding from existing tree"
fi

fix_script_perms "$ROOT/scripts"
refresh_systemd_units

if [[ -n "$TARGET_VERSION" && -f "$DEPLOY/.env" ]]; then
  if grep -q '^APP_VERSION=' "$DEPLOY/.env"; then
    sed -i "s|^APP_VERSION=.*|APP_VERSION=${TARGET_VERSION}|" "$DEPLOY/.env"
  else
    echo "APP_VERSION=${TARGET_VERSION}" >> "$DEPLOY/.env"
  fi
fi

cd "$DEPLOY"
if [[ "$HARD_MODE" -eq 1 ]]; then
  set_progress 50 build "Hard rebuild (docker compose build --no-cache --pull)"
  docker compose --env-file .env build --no-cache --pull
else
  set_progress 50 build "Building stack images"
  docker compose --env-file .env build
fi

if [[ -d "$ROOT/.git" ]]; then
  git -C "$ROOT" rev-parse HEAD > "$ROOT/data/installed.commit"
  chmod 0664 "$ROOT/data/installed.commit" 2>/dev/null || true
fi
chown -R 65534:65534 "$ROOT/data" "$BACKUP_DIR" 2>/dev/null || true
chmod 0775 "$ROOT/data" "$BACKUP_DIR" 2>/dev/null || true

set_progress 70 tls "Ensuring self-signed TLS certificate"
bash "$ROOT/scripts/ensure-tls-cert.sh" || true

set_progress 75 restart "Restarting accessguard service"
if systemctl is-active --quiet accessguard.service 2>/dev/null; then
  systemctl restart accessguard.service
else
  docker compose --env-file .env up -d --remove-orphans
fi

set_progress 90 health "Waiting for health check"
ok=0
for _ in $(seq 1 40); do
  if curl -fkSs --connect-timeout 3 --max-time 8 \
    "https://127.0.0.1:${AG_PORT}/api/health" >/dev/null 2>&1; then
    ok=1
    break
  fi
  sleep 3
done

if [[ "$ok" != "1" ]]; then
  echo "Health check failed — attempting rollback"
  set_progress 95 rollback "Restoring database and previous stack"
  if [[ -f "$DUMP" ]]; then
    docker compose --env-file .env exec -T postgres \
      psql -U "${POSTGRES_USER:-accessguard}" -d "${POSTGRES_DB:-accessguard}" \
      -c "DROP SCHEMA public CASCADE; CREATE SCHEMA public;" || true
    docker compose --env-file .env exec -T postgres \
      psql -U "${POSTGRES_USER:-accessguard}" -d "${POSTGRES_DB:-accessguard}" < "$DUMP" || true
  fi
  if [[ -d "$ROOT/.git" ]] && [[ -f "$ROOT/data/installed.commit.bak" ]]; then
    git -C "$ROOT" checkout -q "$(cat "$ROOT/data/installed.commit.bak")" || true
    docker compose --env-file .env build || true
  fi
  systemctl restart accessguard.service 2>/dev/null || docker compose --env-file .env up -d --remove-orphans || true
  exit 1
fi

if [[ -f "$ROOT/data/installed.commit" ]]; then
  cp "$ROOT/data/installed.commit" "$ROOT/data/installed.commit.bak" || true
fi

echo "update ok dump=${DUMP}"
