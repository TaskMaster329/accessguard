#!/usr/bin/env bash
# Restore executable bits and data dir ownership for the API container (USER nobody = 65534).
# Safe to re-run. Usage: sudo bash /opt/accessguard/scripts/fix-perms.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
# Must match server/Dockerfile USER nobody
API_UID="${AG_API_UID:-65534}"
API_GID="${AG_API_GID:-65534}"

fix_dir() {
  local dir="$1"
  [[ -d "$dir" ]] || return 0
  shopt -s nullglob
  local files=("$dir"/*.sh)
  if ((${#files[@]})); then
    chmod a+x "${files[@]}"
    echo "perms=+x ${#files[@]} script(s) in ${dir}"
  fi
  shopt -u nullglob
}

fix_data_perms() {
  mkdir -p "$ROOT/data/updates" "$ROOT/backups"
  chown -R "${API_UID}:${API_GID}" "$ROOT/data" "$ROOT/backups" 2>/dev/null || true
  chmod 0775 "$ROOT/data" "$ROOT/backups" 2>/dev/null || true
  chmod 0775 "$ROOT/data/updates" 2>/dev/null || true
  # Keep bootstrap password private if present
  if [[ -f "$ROOT/data/initial_admin_password.txt" ]]; then
    chmod 0600 "$ROOT/data/initial_admin_password.txt" 2>/dev/null || true
  fi
  echo "data_perms=uid=${API_UID} gid=${API_GID} under ${ROOT}/data"
}

fix_dir "$ROOT/scripts"
fix_dir "$ROOT/integrations/linux-pam/tests"
fix_data_perms

if [[ -d "$ROOT/packaging/systemd" ]]; then
  chmod a+r "$ROOT/packaging/systemd"/* 2>/dev/null || true
fi

echo "permissions restored under ${ROOT}"
