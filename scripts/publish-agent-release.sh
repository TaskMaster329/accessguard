#!/usr/bin/env bash
# Build accessguard-agent .deb, place under data/updates/, register in DB (no Admin login).
#
#   sudo AG_INSTALL_DIR=/opt/accessguard bash scripts/publish-agent-release.sh 0.1.18 linux
set -euo pipefail

VERSION="${1:?version e.g. 0.1.18}"
OS_FAMILY="${2:-linux}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
AG_INSTALL_DIR="${AG_INSTALL_DIR:-/opt/accessguard}"
AG_REPO_DIR="${AG_REPO_DIR:-$ROOT}"
COMPOSE_DIR="${AG_COMPOSE_DIR:-${AG_INSTALL_DIR}/deploy}"
UPDATES_DIR="${AG_INSTALL_DIR}/data/updates"
ENV_FILE="${AG_ENV_FILE:-${COMPOSE_DIR}/.env}"

[[ "$OS_FAMILY" == "linux" ]] || { echo "deb publish currently supports linux only (got $OS_FAMILY)"; exit 1; }

mkdir -p "$UPDATES_DIR"
echo "==> Building .deb ${VERSION}"
OUT_DIR="$(mktemp -d /tmp/ag-deb-out.XXXXXX)"
trap 'rm -rf "$OUT_DIR"' EXIT
AG_REPO_DIR="$AG_REPO_DIR" OUT_DIR="$OUT_DIR" bash "$AG_REPO_DIR/scripts/build-agent-deb.sh" "$VERSION"

DEB_SRC="$(ls -1 "$OUT_DIR"/accessguard-agent_${VERSION}_amd64.deb | head -1)"
[[ -f "$DEB_SRC" ]] || { echo "deb not built"; exit 1; }
BIN_NAME="$(basename "$DEB_SRC")"
install -m 0644 "$DEB_SRC" "${UPDATES_DIR}/${BIN_NAME}"

SUM="$(sha256sum "${UPDATES_DIR}/${BIN_NAME}" | awk '{print $1}')"
echo "sha256=${SUM}"
echo "file=${UPDATES_DIR}/${BIN_NAME}"

chown -R 65534:65534 "$UPDATES_DIR" 2>/dev/null || chown -R nobody:nogroup "$UPDATES_DIR" 2>/dev/null || true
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
    set -a; # shellcheck disable=SC1090
    source "$ENV_FILE"; set +a
    user="${POSTGRES_USER:-$user}"
    db="${POSTGRES_DB:-$db}"
  fi
  if command -v docker >/dev/null 2>&1 && [[ -f "${COMPOSE_DIR}/docker-compose.yml" ]]; then
    echo "==> Register .deb release via postgres (no admin auth)"
    printf '%s\n' "$SQL" | docker compose -f "${COMPOSE_DIR}/docker-compose.yml" --env-file "$ENV_FILE" \
      exec -T postgres psql -U "$user" -d "$db" -v ON_ERROR_STOP=1
    return 0
  fi
  if command -v psql >/dev/null 2>&1 && [[ -n "${DATABASE_URL:-}" ]]; then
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
  echo "WARN: postgres unavailable — wrote ${MANIFEST}"
fi

# Also keep a copy in dist/ for gh release attach
mkdir -p "$AG_REPO_DIR/dist"
cp -f "${UPDATES_DIR}/${BIN_NAME}" "$AG_REPO_DIR/dist/" 2>/dev/null || true

echo "OK: published deb ${BIN_NAME}"
echo "Agents will dpkg -i automatically on next heartbeat (~1 min)."
