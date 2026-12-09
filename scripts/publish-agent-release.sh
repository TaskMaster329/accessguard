#!/usr/bin/env bash
# Build agent binary, place under data/updates/, register via Admin API.
#
# Usage (on AccessGuard server host):
#   sudo AG_SERVER_URL='https://accessguard.example.local' \
#        AG_ADMIN_USER='admin@local' \
#        AG_ADMIN_PASS='...' \
#        bash scripts/publish-agent-release.sh 0.1.16 linux
#
# Or with local checkout + AG_INSTALL_DIR=/opt/accessguard
set -euo pipefail

VERSION="${1:?version e.g. 0.1.16}"
OS_FAMILY="${2:-linux}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
AG_INSTALL_DIR="${AG_INSTALL_DIR:-/opt/accessguard}"
AG_SERVER_URL="${AG_SERVER_URL:?set AG_SERVER_URL}"
AG_ADMIN_USER="${AG_ADMIN_USER:?set AG_ADMIN_USER}"
AG_ADMIN_PASS="${AG_ADMIN_PASS:?set AG_ADMIN_PASS}"
AG_INSECURE="${AG_INSECURE:-1}"
AG_REPO_DIR="${AG_REPO_DIR:-$ROOT}"
UPDATES_DIR="${AG_INSTALL_DIR}/data/updates"

CURL=(curl -sS)
if [[ "$AG_INSECURE" == "1" || "$AG_INSECURE" == "true" ]]; then
  CURL+=(-k)
fi

[[ "$OS_FAMILY" == "linux" || "$OS_FAMILY" == "windows" ]] || { echo "os must be linux|windows"; exit 1; }

mkdir -p "$UPDATES_DIR"
echo "==> Building agent ${VERSION} (${OS_FAMILY})"
(
  cd "$AG_REPO_DIR/agent"
  if [[ "$OS_FAMILY" == "linux" ]]; then
    GOOS=linux GOARCH=amd64 go build -ldflags "-X main.version=${VERSION}" -o accessguard-agent ./cmd/agent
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

COOKIE_JAR="$(mktemp)"
trap 'rm -f "$COOKIE_JAR"' EXIT

echo "==> Admin login"
LOGIN="$("${CURL[@]}" -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
  -H 'Content-Type: application/json' \
  -X POST "${AG_SERVER_URL}/api/v1/admin/auth/login" \
  -d "{\"email\":\"${AG_ADMIN_USER}\",\"password\":\"${AG_ADMIN_PASS}\"}")"
CSRF="$(printf '%s' "$LOGIN" | sed -n 's/.*"csrf_token"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')"
if [[ -z "$CSRF" ]]; then
  ME="$("${CURL[@]}" -c "$COOKIE_JAR" -b "$COOKIE_JAR" "${AG_SERVER_URL}/api/v1/admin/auth/me")"
  CSRF="$(printf '%s' "$ME" | sed -n 's/.*"csrf_token"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p')"
fi
[[ -n "$CSRF" ]] || { echo "login/csrf failed: $LOGIN"; exit 1; }

echo "==> Register release"
RESP="$("${CURL[@]}" -c "$COOKIE_JAR" -b "$COOKIE_JAR" \
  -H "Content-Type: application/json" \
  -H "X-CSRF-Token: ${CSRF}" \
  -X POST "${AG_SERVER_URL}/api/v1/admin/agent-releases" \
  -d "{\"version\":\"${VERSION}\",\"os_family\":\"${OS_FAMILY}\",\"checksum_sha256\":\"${SUM}\",\"file_path\":\"${BIN_NAME}\",\"channel\":\"stable\",\"signature_b64\":\"unsigned\"}")"
echo "$RESP" | head -c 400
echo
echo "OK: published ${OS_FAMILY} ${VERSION}. In UI → Updates → Roll out."
