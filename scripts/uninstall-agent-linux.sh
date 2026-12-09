#!/usr/bin/env bash
# Full rollback of AccessGuard agent on Ubuntu/Debian:
# - strip pam_accessguard from PAM stacks
# - stop/disable service
# - purge package + config
#
#   sudo bash uninstall-agent-linux.sh
set -euo pipefail

[[ "${EUID}" -eq 0 ]] || { echo "Run as root" >&2; exit 1; }

strip_pam() {
  local f
  for f in /etc/pam.d/sshd /etc/pam.d/login /etc/pam.d/common-auth /etc/pam.d/common-account; do
    [[ -f "$f" ]] || continue
    if grep -q 'pam_accessguard\.so' "$f" 2>/dev/null; then
      cp -a "$f" "${f}.accessguard-uninstall.bak.$(date +%s)" 2>/dev/null || true
      # Remove only AccessGuard lines — leave the rest of the stack intact.
      sed -i '/pam_accessguard\.so/d' "$f"
      echo "==> stripped pam_accessguard from $f"
    fi
  done
}

echo "==> Removing AccessGuard PAM hooks"
strip_pam

if command -v systemctl >/dev/null 2>&1; then
  systemctl stop accessguard-agent.service >/dev/null 2>&1 || true
  systemctl disable accessguard-agent.service >/dev/null 2>&1 || true
fi

if dpkg -l accessguard-agent >/dev/null 2>&1; then
  echo "==> dpkg --purge accessguard-agent"
  DEBIAN_FRONTEND=noninteractive dpkg --purge accessguard-agent || \
    DEBIAN_FRONTEND=noninteractive apt-get purge -y accessguard-agent || true
else
  echo "==> package accessguard-agent not installed — removing leftover files"
fi

# Safety: PAM again after purge (postrm should also do this)
strip_pam

rm -rf /etc/accessguard /var/lib/accessguard /var/run/accessguard
rm -f /usr/local/bin/accessguard-agent /usr/bin/accessguard-agent 2>/dev/null || true
rm -f /lib/x86_64-linux-gnu/security/pam_accessguard.so /lib/security/pam_accessguard.so 2>/dev/null || true

if command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload || true
  systemctl reset-failed accessguard-agent.service >/dev/null 2>&1 || true
fi

echo "OK: AccessGuard agent and PAM hooks removed."
