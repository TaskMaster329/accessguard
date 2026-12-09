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

`data/` must be writable by the API container (`USER nobody` → uid **65534**).  
If UI shows `open /data/update.requested: permission denied`:

```bash
sudo bash /opt/accessguard/scripts/fix-perms.sh
# or:
sudo chown -R 65534:65534 /opt/accessguard/data /opt/accessguard/backups
sudo chmod 0775 /opt/accessguard/data /opt/accessguard/backups
```

## Agent packages (server-side rollout)

1. On AccessGuard host: `scripts/publish-agent-release.sh <version> linux|windows`
2. UI → Updates → fleet table → **Update outdated** (queues `device_commands.update`)
3. Agent heartbeat: download → SHA-256 verify → replace binary → exit → systemd restart

See [agent-ops.md](agent-ops.md).

## Compatibility

See [compatibility.md](compatibility.md).
