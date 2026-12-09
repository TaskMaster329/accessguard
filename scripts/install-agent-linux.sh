#!/usr/bin/env bash
# Install AccessGuard agent from .deb on Ubuntu/Debian.
#
#   sudo AG_SERVER_URL='https://accessguard.example.local' \
#        AG_ENROLLMENT_TOKEN='...' \
#        AG_INSECURE_TLS=1 \
#        bash install-agent-linux.sh
set -euo pipefail

need_root() {
  [[ "${EUID}" -eq 0 ]] || { echo "Run as root: sudo bash $0" >&2; exit 1; }
}
die() { echo "ERROR: $*" >&2; exit 1; }

AG_SERVER_URL="${AG_SERVER_URL:?set AG_SERVER_URL}"
AG_ENROLLMENT_TOKEN="${AG_ENROLLMENT_TOKEN:?set AG_ENROLLMENT_TOKEN}"
AG_INSECURE_TLS="${AG_INSECURE_TLS:-0}"
AG_CA_BUNDLE="${AG_CA_BUNDLE:-}"
AG_PROXY_URL="${AG_PROXY_URL:-}"
AG_BREAKGLASS_USER="${AG_BREAKGLASS_USER:-}"
AG_VERSION="${AG_VERSION:-0.1.20}"
AG_REPO_URL="${AG_REPO_URL:-https://github.com/TaskMaster329/accessguard.git}"
AG_REPO_REF="${AG_REPO_REF:-v${AG_VERSION}}"
AG_REPO_DIR="${AG_REPO_DIR:-}"
AG_DEB_URL="${AG_DEB_URL:-}"
CONFIG_DIR="/etc/accessguard"
CONFIG_FILE="${CONFIG_DIR}/agent.json"
AGENT_BIN="/usr/bin/accessguard-agent"

need_root
export DEBIAN_FRONTEND=noninteractive
apt-get update -y
apt-get install -y ca-certificates curl

TMP="$(mktemp -d /tmp/accessguard-install.XXXXXX)"
trap 'rm -rf "$TMP"' EXIT

install_deb() {
  local deb="$1"
  [[ -f "$deb" ]] || die "deb missing: $deb"
  echo "==> dpkg -i $(basename "$deb")"
  dpkg -i "$deb" || apt-get install -yf
  dpkg -i "$deb"
}

if [[ -n "$AG_DEB_URL" ]]; then
  echo "==> Download deb: $AG_DEB_URL"
  curl -fsSL "$AG_DEB_URL" -o "$TMP/accessguard-agent.deb"
  install_deb "$TMP/accessguard-agent.deb"
elif [[ -n "${AG_DEB_FILE:-}" ]]; then
  install_deb "$AG_DEB_FILE"
else
  # Build .deb from sources (needs go + dpkg-deb + pam headers)
  apt-get install -y git golang-go build-essential libpam0g-dev dpkg-dev
  if [[ -z "$AG_REPO_DIR" ]]; then
    AG_REPO_DIR="$(mktemp -d /tmp/accessguard-src.XXXXXX)"
    git clone --depth 1 --branch "$AG_REPO_REF" "$AG_REPO_URL" "$AG_REPO_DIR" \
      || git clone --depth 1 --branch main "$AG_REPO_URL" "$AG_REPO_DIR"
  fi
  OUT_DIR="$TMP" bash "$AG_REPO_DIR/scripts/build-agent-deb.sh" "$AG_VERSION"
  install_deb "$TMP/accessguard-agent_${AG_VERSION}_amd64.deb"
fi

[[ -x "$AGENT_BIN" ]] || die "agent binary missing after dpkg: $AGENT_BIN"

INSECURE=false
if [[ "$AG_INSECURE_TLS" == "1" || "$AG_INSECURE_TLS" == "true" ]]; then
  INSECURE=true
fi

mkdir -p "$CONFIG_DIR" /var/lib/accessguard
chmod 0750 "$CONFIG_DIR" /var/lib/accessguard
umask 077
cat >"$CONFIG_FILE" <<EOF
{
  "server_url": "${AG_SERVER_URL}",
  "ca_bundle": "${AG_CA_BUNDLE}",
  "proxy_url": "${AG_PROXY_URL}",
  "enrollment_token": "${AG_ENROLLMENT_TOKEN}",
  "device_id": "",
  "device_token": "",
  "state_dir": "/var/lib/accessguard",
  "agent_version": "${AG_VERSION}",
  "os_family": "linux",
  "insecure_tls": ${INSECURE}
}
EOF
chmod 0600 "$CONFIG_FILE"

if [[ -n "$AG_BREAKGLASS_USER" ]]; then
  mkdir -p /etc/systemd/system/accessguard-agent.service.d
  cat >/etc/systemd/system/accessguard-agent.service.d/breakglass.conf <<EOF
[Service]
Environment=ACCESSGUARD_BREAKGLASS_USER=${AG_BREAKGLASS_USER}
EOF
  systemctl daemon-reload
fi

# Already enrolled (re-run / retry) — skip token exchange.
if grep -q '"device_id": "' "$CONFIG_FILE" && ! grep -q '"device_id": ""' "$CONFIG_FILE"; then
  echo "==> Already enrolled (device_id present) — skipping enroll"
else
  [[ -n "${AG_ENROLLMENT_TOKEN}" ]] || die "AG_ENROLLMENT_TOKEN empty"
  echo "==> Enrolling device (one-shot)"
  if ! "$AGENT_BIN" -config "$CONFIG_FILE" -enroll; then
    die "enroll failed — token invalid/expired/used, or server unreachable. Generate a fresh token in UI → Devices → Enrollment"
  fi
  grep -q '"device_id"' "$CONFIG_FILE" && ! grep -q '"device_id": ""' "$CONFIG_FILE" \
    || die "enroll did not persist device_id"
fi

systemctl enable --now accessguard-agent.service

echo
echo "OK: accessguard-agent ${AG_VERSION} installed via deb."
echo "  1) UI → Devices → Approve"
echo "  2) systemctl status accessguard-agent"
echo "  3) $AGENT_BIN -config $CONFIG_FILE -test-login -username YOUR_USER -auth-type linux_ssh"
echo "Config: ${CONFIG_FILE}"
