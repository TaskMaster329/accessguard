#!/usr/bin/env bash
# Force hard update (dirty tree / stuck apply / no-cache rebuild).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
exec bash "${ROOT}/scripts/manual-update.sh" --hard "$@"
