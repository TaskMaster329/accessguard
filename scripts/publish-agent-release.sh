#!/usr/bin/env bash
# Build agent binary, place under data/updates/, register in DB locally (no Admin login).
#
# Usage (on AccessGuard server host):
#   sudo AG_INSTALL_DIR=/opt/accessguard \
#        bash scripts/publish-agent-release.sh 0.1.17 linux
#
# Agents pick up the new package automatically on heartbeat (no UI login / rollout).
set -euo pipefail

VERSION="${1:?version e.g. 0.1.17}"
OS_FAMILY="${2:-linux}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
AG_INSTALL_DIR="${AG_INSTALL_DIR:-/opt/accessguard}"
AG_REPO_DIR="${AG_REPO_DIR:-$ROOT}"
COMPOSE_DIR="${AG_COMPOSE_DIR:-${AG_INSTALL_DIR}/deploy}"
UPDATES_DIR="${AG_INSTALL_DIR}/data/updates"
ENV_FILE="${AG_ENV_FILE:-${COMPOSE_DIR}/.env}"

[[ "$OS_FAMILY" == "linux" || "$OS_FAMILY" == "windows" ]] || { echo "os must be linux|windows"; exit 1; }

mkdir -p "$UPDATES_DIR"
echo "==> Building agent ${VERSION} (${OS_FAMILY})"
(
  cd "$AG_REPO_DIR/agent"
  if [[ "$OS_FAMILY" == "linux" ]]; then
    GOOS=linux GOARCH=amd64 go build -o accessguard-agent ./cmd/agent
    BIN_SRC=accessguard-agent
    BIN_NAME="accessguard-agent-linux-${VERSION}"
  else
    GOOS=windows GOARCH=amd64 go build -o accessguard-agent.exe ./cmd/agent
    BIN_SRC=accessguard-agent.exe
    BIN_NAME="accessguard-agent-windows-${VERSION}.exe"
  fi
  install -m 0755 "$BIN_SRC" "${UPDATES_DIR}/${BIN_NAME}"
)

SUM="$(sha256sum "${UPDATES_DIR}/${BIN_NAME}" | awk '{print $1}')"
echo "sha256=${SUM}"
echo "file=${UPDATES_DIR}/${BIN_NAME}"

# Ensure API container can read the package (nobody / 65534).
if id nobody >/dev/null 2>&1; then
  chown -R nobody:nogroup "$UPDATES_DIR" 2>/dev/null || chown -R 65534:65534 "$UPDATES_DIR" 2>/dev/null || true
fi
chmod 0755 "$UPDATES_DIR" 2>/dev/null || true
chmod 0644 "${UPDATES_DIR}/${BIN_NAME}" 2>/dev/null || true

sql_escape() { printf "%s" "$1" | sed "s/'/''/g"; }
V="$(sql_escape "$VERSION")"
OS="$(sql_escape "$OS_FAMILY")"
S="$(sql_escape "$SUM")"
F="$(sql_escape "$BIN_NAME")"

SQL=$(cat <<EOF
DELETE FROM agent_releases WHERE version='${V}' AND os_family='${OS}';
INSERT INTO agent_releases(version, os_family, checksum_sha256, signature_b64, min_server, channel, file_path)
VALUES('${V}','${OS}','${S}','unsigned','0.1.0','stable','${F}');
EOF
)

register_psql() {
  local user db
  user="${POSTGRES_USER:-accessguard}"
  db="${POSTGRES_DB:-accessguard}"
  if [[ -f "$ENV_FILE" ]]; then
    # shellcheck disable=SC1090
    set -a; source "$ENV_FILE"; set +a
    user="${POSTGRES_USER:-$user}"
    db="${POSTGRES_DB:-$db}"
  fi
  if command -v docker >/dev/null 2>&1 && [[ -f "${COMPOSE_DIR}/docker-compose.yml" ]]; then
    echo "==> Register release via docker compose postgres (no admin auth)"
    printf '%s\n' "$SQL" | docker compose -f "${COMPOSE_DIR}/docker-compose.yml" --env-file "$ENV_FILE" \
      exec -T postgres psql -U "$user" -d "$db" -v ON_ERROR_STOP=1
    return 0
  fi
  if command -v psql >/dev/null 2>&1 && [[ -n "${DATABASE_URL:-}" ]]; then
    echo "==> Register release via DATABASE_URL"
    printf '%s\n' "$SQL" | psql "$DATABASE_URL" -v ON_ERROR_STOP=1
    return 0
  fi
  return 1
}

if ! register_psql; then
  MANIFEST="${UPDATES_DIR}/${BIN_NAME}.json"
  cat >"$MANIFEST" <<EOF
{"version":"${VERSION}","os_family":"${OS_FAMILY}","checksum_sha256":"${SUM}","file_path":"${BIN_NAME}","channel":"stable","signature_b64":"unsigned"}
EOF
  echo "WARN: postgres unavailable — wrote ${MANIFEST}; API will import on next scan"
fi

echo "OK: published ${OS_FAMILY} ${VERSION}."
echo "Agents auto-update on next heartbeat (~1 min). No Admin login / Rollout needed."
