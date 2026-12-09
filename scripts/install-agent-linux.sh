#!/usr/bin/env bash
# Install AccessGuard agent (+ optional PAM) on Ubuntu/Debian.
#
# Example:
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
AG_INSTALL_PAM="${AG_INSTALL_PAM:-1}"
AG_PAM_SSHD="${AG_PAM_SSHD:-1}"
AG_REPO_URL="${AG_REPO_URL:-https://github.com/TaskMaster329/accessguard.git}"
AG_REPO_REF="${AG_REPO_REF:-main}"
AG_REPO_DIR="${AG_REPO_DIR:-}"
AGENT_BIN="/usr/local/bin/accessguard-agent"
CONFIG_DIR="/etc/accessguard"
CONFIG_FILE="${CONFIG_DIR}/agent.json"
UNIT_DST="/etc/systemd/system/accessguard-agent.service"

need_root

export DEBIAN_FRONTEND=noninteractive
apt-get update -y
apt-get install -y ca-certificates curl git golang-go build-essential libpam0g-dev

if [[ -z "$AG_REPO_DIR" ]]; then
  AG_REPO_DIR="$(mktemp -d /tmp/accessguard-src.XXXXXX)"
  git clone --depth 1 --branch "$AG_REPO_REF" "$AG_REPO_URL" "$AG_REPO_DIR"
  CLEAN_REPO=1
else
  CLEAN_REPO=0
  [[ -d "$AG_REPO_DIR/agent" ]] || die "AG_REPO_DIR missing agent/: $AG_REPO_DIR"
fi

echo "==> Building agent"
(
  cd "$AG_REPO_DIR/agent"
  go build -o accessguard-agent ./cmd/agent
  install -m 0755 accessguard-agent "$AGENT_BIN"
)

mkdir -p "$CONFIG_DIR" /var/run/accessguard
chmod 0750 "$CONFIG_DIR"

INSECURE=false
if [[ "$AG_INSECURE_TLS" == "1" || "$AG_INSECURE_TLS" == "true" ]]; then
  INSECURE=true
fi

umask 077
cat >"$CONFIG_FILE" <<EOF
{
  "server_url": "${AG_SERVER_URL}",
  "ca_bundle": "${AG_CA_BUNDLE}",
  "proxy_url": "${AG_PROXY_URL}",
  "enrollment_token": "${AG_ENROLLMENT_TOKEN}",
  "device_id": "",
  "device_token": "",
  "state_dir": "${CONFIG_DIR}",
  "agent_version": "0.1.15",
  "os_family": "linux",
  "insecure_tls": ${INSECURE}
}
EOF
chmod 0600 "$CONFIG_FILE"

echo "==> Enrolling device (one-shot)"
"$AGENT_BIN" -config "$CONFIG_FILE" -enroll
# -enroll must exit after writing device_id/device_token into config
grep -q '"device_id": "' "$CONFIG_FILE" && grep -vq '"device_id": ""' "$CONFIG_FILE" \
  || die "enroll did not persist device_id into ${CONFIG_FILE}"

install -m 0644 "$AG_REPO_DIR/agent/linux/accessguard-agent.service" "$UNIT_DST"
if [[ -n "$AG_BREAKGLASS_USER" ]]; then
  mkdir -p /etc/systemd/system/accessguard-agent.service.d
  cat >/etc/systemd/system/accessguard-agent.service.d/breakglass.conf <<EOF
[Service]
Environment=ACCESSGUARD_BREAKGLASS_USER=${AG_BREAKGLASS_USER}
EOF
fi

systemctl daemon-reload
systemctl enable --now accessguard-agent.service

if [[ "$AG_INSTALL_PAM" == "1" ]]; then
  echo "==> Building PAM module"
  (
    cd "$AG_REPO_DIR/integrations/linux-pam"
    make clean >/dev/null 2>&1 || true
    make
    make install
  )
  if [[ "$AG_PAM_SSHD" == "1" && -f /etc/pam.d/sshd ]]; then
    if ! grep -q 'pam_accessguard.so' /etc/pam.d/sshd; then
      cp -a /etc/pam.d/sshd "/etc/pam.d/sshd.accessguard.bak.$(date +%s)"
      # Insert after first pam_unix/pam_sss auth line if present, else append.
      if grep -qE '^auth\s+.*pam_(unix|sss)\.so' /etc/pam.d/sshd; then
        awk '
          BEGIN{done=0}
          {
            print
            if (!done && $0 ~ /^auth[[:space:]]+.*pam_(unix|sss)\.so/) {
              print "auth     required pam_accessguard.so auth_type=linux_ssh"
              done=1
            }
          }
          END{
            if (!done) print "auth     required pam_accessguard.so auth_type=linux_ssh"
          }
        ' /etc/pam.d/sshd > /etc/pam.d/sshd.accessguard.new
        mv /etc/pam.d/sshd.accessguard.new /etc/pam.d/sshd
      else
        printf '\nauth     required pam_accessguard.so auth_type=linux_ssh\n' >> /etc/pam.d/sshd
      fi
      if ! grep -qE '^account[[:space:]]+.*pam_accessguard\.so' /etc/pam.d/sshd; then
        printf 'account  required pam_accessguard.so\n' >> /etc/pam.d/sshd
      fi
      echo "PAM sshd updated (backup in /etc/pam.d/sshd.accessguard.bak.*)"
      systemctl reload ssh 2>/dev/null || systemctl reload sshd 2>/dev/null || true
    else
      echo "PAM sshd already contains pam_accessguard.so — left unchanged"
    fi
  fi
fi

if [[ "$CLEAN_REPO" == "1" ]]; then
  rm -rf "$AG_REPO_DIR"
fi

echo
echo "OK: agent installed and enrolled."
echo "Flow:"
echo "  1) Admin UI → Devices → Approve this device"
echo "  2) systemctl status accessguard-agent  (socket /var/run/accessguard/agent.sock)"
echo "  3) Optional dry-run without SSH:"
echo "       sudo $AGENT_BIN -config $CONFIG_FILE -test-login -username YOUR_USER -auth-type linux_ssh"
echo "     → Approve in UI/Telegram within ~120s"
echo "  4) Test a NEW ssh session (keep this session open)"
echo "Config: ${CONFIG_FILE}"
