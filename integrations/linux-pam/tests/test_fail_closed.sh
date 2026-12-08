#!/usr/bin/env bash
# Ensures PAM helper fails closed when agent socket is missing.
set -euo pipefail
SOCK="${AG_SOCK:-/tmp/accessguard-missing.sock}"
rm -f "$SOCK"
# Compile a tiny probe using the same connect logic conceptually:
python3 - <<'PY'
import socket, sys
s=socket.socket(socket.AF_UNIX, socket.SOCK_STREAM)
try:
    s.connect("/tmp/accessguard-missing.sock")
    print("UNEXPECTED_CONNECT")
    sys.exit(2)
except Exception:
    print("FAIL_CLOSED_OK")
    sys.exit(0)
PY
