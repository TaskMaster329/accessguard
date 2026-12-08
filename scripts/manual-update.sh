#!/usr/bin/env bash
# Manual update to a GitHub Release tag (default: latest stable).
#
# Usage:
#   sudo /opt/accessguard/scripts/manual-update.sh
#   sudo /opt/accessguard/scripts/manual-update.sh v0.1.0
#   sudo /opt/accessguard/scripts/manual-update.sh --hard
set -euo pipefail

ROOT="${AG_INSTALL_DIR:-/opt/accessguard}"
DEPLOY="${ROOT}/deploy"
REPO="${AG_REPO:-TaskMaster329/accessguard}"
HARD_MODE=0
REQUESTED=""

for arg in "$@"; do
  case "$arg" in
    --hard|-H) HARD_MODE=1 ;;
    -*)
      echo "Unknown flag: $arg (supported: --hard)" >&2
      exit 1
      ;;
    *) REQUESTED="$arg" ;;
  esac
done

need_root() {
  [[ "${EUID}" -eq 0 ]] || { echo "Run as root: sudo bash $0" >&2; exit 1; }
}

latest_tag() {
  local tag
  tag="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | sed -n 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' | head -n1)"
  if [[ -z "$tag" ]]; then
    tag="$(curl -fsSIL "https://github.com/${REPO}/releases/latest" | tr -d '\r' | awk -F/ 'tolower($0) ~ /^location:/ {print $NF; exit}')"
  fi
  echo "${tag}"
}

normalize_tag() {
  local v="$1"
  v="${v#v}"
  echo "v${v}"
}

need_root
[[ -d "$ROOT/.git" ]] || { echo "Not a git install under ${ROOT}" >&2; exit 1; }
[[ -f "$DEPLOY/.env" ]] || { echo "Missing ${DEPLOY}/.env" >&2; exit 1; }

# Ensure scripts are executable before applying (git checkout may drop +x).
bash "$ROOT/scripts/fix-perms.sh" 2>/dev/null || chmod a+x "$ROOT/scripts"/*.sh 2>/dev/null || true

TAG=""
if [[ -n "$REQUESTED" ]]; then
  TAG="$(normalize_tag "$REQUESTED")"
else
  TAG="$(latest_tag)"
  [[ -n "$TAG" ]] || { echo "Could not resolve latest release for ${REPO}" >&2; exit 1; }
  TAG="$(normalize_tag "$TAG")"
fi

mkdir -p "$ROOT/data"
MARKER="${ROOT}/data/update.requested"
PROGRESS="${ROOT}/data/update.progress"
rm -f "$MARKER"
if [[ "$HARD_MODE" -eq 1 ]]; then
  rm -f "$PROGRESS"
fi

FROM_VER="$(awk -F= '/^APP_VERSION=/{print $2; exit}' "$DEPLOY/.env" | tr -d '\r')"
FROM_VER="${FROM_VER:-0.0.0}"
MODE="normal"
HARD="0"
if [[ "$HARD_MODE" -eq 1 ]]; then
  MODE="hard"
  HARD="1"
fi

cat >"$MARKER" <<EOF
requestedAt=$(date -u +%Y-%m-%dT%H:%M:%SZ)
fromVersion=${FROM_VER}
toVersion=${TAG#v}
mode=${MODE}
hard=${HARD}
latestTag=${TAG}
htmlUrl=https://github.com/${REPO}/releases/tag/${TAG}
EOF

echo "Wrote ${MARKER} → ${TAG} (hard=${HARD})"
echo "Triggering apply-update via systemd (or direct)…"

if systemctl is-enabled --quiet accessguard-update.path 2>/dev/null; then
  # Touch again to ensure PathChanged
  sleep 0.2
  touch "$MARKER"
  systemctl start accessguard-update.service || true
  echo "Started accessguard-update.service — follow ${ROOT}/data/update.log"
else
  AG_INSTALL_DIR="$ROOT" bash "$ROOT/scripts/apply-update.sh"
fi
