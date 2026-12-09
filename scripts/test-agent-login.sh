#!/usr/bin/env bash
# Simulate host login approval against AccessGuard server via local agent binary.
# Device must already be enrolled + Admin-approved.
#
#   sudo bash scripts/test-agent-login.sh [username]
set -euo pipefail
CONFIG="${AG_CONFIG:-/etc/accessguard/agent.json}"
BIN="${AG_AGENT_BIN:-/usr/local/bin/accessguard-agent}"
USER_NAME="${1:-${SUDO_USER:-${USER:-root}}}"
AUTH_TYPE="${AG_AUTH_TYPE:-linux_ssh}"

[[ -x "$BIN" ]] || { echo "missing agent binary: $BIN" >&2; exit 1; }
[[ -f "$CONFIG" ]] || { echo "missing config: $CONFIG" >&2; exit 1; }

echo "→ health socket"
if [[ -S /var/run/accessguard/agent.sock ]]; then
  printf '{"action":"health"}\n' | timeout 3 socat - UNIX-CONNECT:/var/run/accessguard/agent.sock 2>/dev/null \
    || printf '{"action":"health"}\n' | timeout 3 nc -U /var/run/accessguard/agent.sock 2>/dev/null \
    || true
else
  echo "WARN: agent.sock missing — is accessguard-agent.service running?"
fi

echo "→ request approval as ${USER_NAME} (${AUTH_TYPE}), waiting up to 120s…"
echo "  Approve/Deny in Admin UI or Telegram."
exec "$BIN" -config "$CONFIG" -test-login -username "$USER_NAME" -auth-type "$AUTH_TYPE"
