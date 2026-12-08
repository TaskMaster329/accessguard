# Updates (server + agents)

## Server update flow (WEBA-compatible)

1. Admin UI / API checks GitHub Releases for `GITHUB_REPO` (default `TaskMaster329/accessguard`).
2. Apply writes `/opt/accessguard/data/update.requested` (API has **no** Docker socket).
3. systemd `accessguard-update.path` starts `accessguard-update.service`.
4. `scripts/apply-update.sh`:
   - PostgreSQL dump → `backups/`
   - `git fetch` + checkout tag (preserve `data/`, `backups/`, `deploy/.env`, `deploy/certs/`)
   - `docker compose build` (+ `--no-cache` for hard)
   - restart `accessguard.service`
   - health check `https://127.0.0.1/api/health`
   - rollback DB on failure

Progress: `data/update.progress`  
Log: `data/update.log`

## Agent packages

1. Build agent binaries for windows/linux.
2. Compute SHA-256 and sign (ed25519).
3. Place under `DATA_DIR/updates/` and register in `agent_releases`.
4. Agents: check → download from server → verify → install → heartbeat report.

## Compatibility

See [compatibility.md](compatibility.md).
