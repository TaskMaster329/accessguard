#!/usr/bin/env bash
# Build accessguard-agent_VERSION_amd64.deb (Ubuntu/Debian amd64).
#
#   bash scripts/build-agent-deb.sh 0.1.18
#   OUT_DIR=/tmp bash scripts/build-agent-deb.sh 0.1.18
set -euo pipefail

VERSION="${1:?version e.g. 0.1.18}"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
OUT_DIR="${OUT_DIR:-${ROOT}/dist}"
STAGE="$(mktemp -d /tmp/accessguard-deb.XXXXXX)"
trap 'rm -rf "$STAGE"' EXIT

ARCH="amd64"
PKG_NAME="accessguard-agent_${VERSION}_${ARCH}.deb"

command -v go >/dev/null || { echo "golang required"; exit 1; }
command -v dpkg-deb >/dev/null || { echo "dpkg-deb required (apt install dpkg-dev)"; exit 1; }

echo "==> Stage tree"
cp -a "$ROOT/packaging/agent-deb/." "$STAGE/"
# Replace version placeholders
sed -i "s/__VERSION__/${VERSION}/g" "$STAGE/DEBIAN/control"
sed -i "s/__VERSION__/${VERSION}/g" "$STAGE/usr/share/accessguard/agent.json.example"

chmod 0755 "$STAGE/DEBIAN/postinst" "$STAGE/DEBIAN/prerm" "$STAGE/DEBIAN/postrm"

echo "==> Build agent binary"
mkdir -p "$STAGE/usr/bin"
(
  cd "$ROOT/agent"
  CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
    -ldflags "-s -w -X main.Version=${VERSION}" \
    -o "$STAGE/usr/bin/accessguard-agent" ./cmd/agent
)
chmod 0755 "$STAGE/usr/bin/accessguard-agent"

echo "==> Build PAM module (best-effort)"
PAM_DEST_DIR="$STAGE/lib/x86_64-linux-gnu/security"
mkdir -p "$PAM_DEST_DIR"
PAM_OK=0
if command -v gcc >/dev/null && { pkg-config --exists pam 2>/dev/null || [[ -f /usr/include/security/pam_modules.h ]]; }; then
  if (
    cd "$ROOT/integrations/linux-pam"
    make clean >/dev/null 2>&1 || true
    make
    install -m 0755 pam_accessguard.so "$PAM_DEST_DIR/pam_accessguard.so"
  ); then
    PAM_OK=1
  fi
fi
if [[ "$PAM_OK" != "1" ]]; then
  echo "WARN: PAM build skipped — install libpam0g-dev to include pam_accessguard.so"
fi

# Installed-size in KiB
SIZE_KB="$(du -sk "$STAGE" | awk '{print $1}')"
if grep -q '^Installed-Size:' "$STAGE/DEBIAN/control"; then
  sed -i "s/^Installed-Size:.*/Installed-Size: ${SIZE_KB}/" "$STAGE/DEBIAN/control"
else
  echo "Installed-Size: ${SIZE_KB}" >> "$STAGE/DEBIAN/control"
fi

mkdir -p "$OUT_DIR"
DEB_PATH="${OUT_DIR}/${PKG_NAME}"
echo "==> dpkg-deb → ${DEB_PATH}"
dpkg-deb --root-owner-group --build "$STAGE" "$DEB_PATH"
sha256sum "$DEB_PATH"
ls -lh "$DEB_PATH"
echo "OK: $DEB_PATH"
