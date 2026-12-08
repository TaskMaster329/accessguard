#!/usr/bin/env bash
# Restore executable bits on shell scripts after git checkout (Windows/WSL often drops +x).
# Safe to re-run. Usage: sudo bash /opt/accessguard/scripts/fix-perms.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"

fix_dir() {
  local dir="$1"
  [[ -d "$dir" ]] || return 0
  # Prefer glob; fall back quietly if empty
  shopt -s nullglob
  local files=("$dir"/*.sh)
  if ((${#files[@]})); then
    chmod a+x "${files[@]}"
    echo "perms=+x ${#files[@]} script(s) in ${dir}"
  fi
  shopt -u nullglob
}

fix_dir "$ROOT/scripts"
fix_dir "$ROOT/integrations/linux-pam/tests"
# install-agent-linux.sh is under scripts/ already covered by fix_dir scripts

# systemd units should be readable
if [[ -d "$ROOT/packaging/systemd" ]]; then
  chmod a+r "$ROOT/packaging/systemd"/* 2>/dev/null || true
fi

echo "script permissions restored under ${ROOT}"
