# AccessGuard

Centralized access approval system for corporate infrastructure.

**Fail Closed:** access is denied until the central server explicitly returns `APPROVED`. The only exception is a per-device local Break-Glass account.

## Install (bare Ubuntu/Debian)

Same pattern as [windows-event-baseline](https://github.com/TaskMaster329/windows-event-baseline): install into `/opt/accessguard` with Docker Compose + systemd + host-side updates.

```bash
curl -fsSL https://raw.githubusercontent.com/TaskMaster329/accessguard/main/scripts/install.sh | sudo bash
```

Optional host/port:

```bash
curl -fsSL https://raw.githubusercontent.com/TaskMaster329/accessguard/main/scripts/install.sh \
  | sudo AG_PUBLIC_HOST='accessguard.example.local' AG_PORT=443 bash
```

After install:

| Item | Path / command |
|------|----------------|
| App | `/opt/accessguard` |
| UI | `https://<host>:443/` (self-signed TLS) |
| HTTP | `:80` → redirect to HTTPS |
| TLS certs | `/opt/accessguard/deploy/certs/` |
| Compose env | `/opt/accessguard/deploy/.env` |
| Data | `/opt/accessguard/data` |
| Backups | `/opt/accessguard/backups` |
| Bootstrap admin password | `/opt/accessguard/data/initial_admin_password.txt` |
| Service | `systemctl start\|stop\|restart\|reload\|status accessguard` |
| Updates | UI → Updates (or Hard update) |
| Manual update | `sudo /opt/accessguard/scripts/manual-update.sh` |
| Hard update | `sudo /opt/accessguard/scripts/hard-update.sh` |
| Fix script +x | `sudo bash /opt/accessguard/scripts/fix-perms.sh` |

Shell scripts are marked executable in git (`100755`). After checkout on Windows/WSL the bit can be lost — `install.sh`, `apply-update.sh` and `manual-update.sh` call `fix-perms.sh` automatically.

## Documentation (rollout)

| Doc | Content |
|-----|---------|
| [docs/rollout.md](docs/rollout.md) | Полный порядок внедрения |
| [docs/linux-agent.md](docs/linux-agent.md) | Пошаговая раскатка агента на Linux + PAM |
| [docs/WHERE.md](docs/WHERE.md) | Где код и что делать дальше |
| [docs/break-glass.md](docs/break-glass.md) | Аварийный доступ |
| [docs/updates.md](docs/updates.md) | Обновления сервера |

### Deploy agents from UI

Admin → **Агенты / Agents**: Wazuh-style wizard.

1. Choose Linux or Windows  
2. Method: **Via server** (URL/token autofilled) or **Manual**  
3. Copy command → run on host → **Approve** device  

Telegram `chat_id` belongs to **Users** (not devices). Bot token → **Notifications**. See [docs/telegram.md](docs/telegram.md).

### Linux agent (кратко)

```bash
sudo AG_SERVER_URL='https://accessguard.example.local' \
     AG_ENROLLMENT_TOKEN='TOKEN_FROM_UI' \
     AG_INSECURE_TLS=1 \
     bash <(curl -fsSL https://raw.githubusercontent.com/TaskMaster329/accessguard/main/scripts/install-agent-linux.sh)
```

Затем в UI: **Devices → Approve**. Подробности: [docs/linux-agent.md](docs/linux-agent.md).

## Updates

### From UI

**Updates** → **Check for updates** → **Update**

Needs a GitHub Release newer than `APP_VERSION`. Log: `/opt/accessguard/data/update.log`.

If apply is stuck or git has local changes → **Hard update**.

API never talks to the Docker socket. It only writes `data/update.requested`; systemd `accessguard-update.path` runs `scripts/apply-update.sh` on the host.

### Manual

```bash
# latest release
sudo /opt/accessguard/scripts/manual-update.sh

# specific tag
sudo /opt/accessguard/scripts/manual-update.sh v0.1.0

# hard update
sudo /opt/accessguard/scripts/hard-update.sh
```

Details: [docs/updates.md](docs/updates.md).

## Repository layout

```
server/           Go API (Approval Engine, RBAC, notify, audit)
web/              React + TypeScript admin panel
agent/            Windows/Linux agent core
integrations/     PAM, Credential Provider, RADIUS/OIDC (planned)
deploy/           docker-compose.yml + nginx + .env.example
packaging/        systemd units
scripts/          install, apply-update, manual-update, backup/restore
docs/             architecture, ADRs, protocol, threat model
```

## Stack

- Backend: Go + PostgreSQL 16
- Admin UI: React + TypeScript + Vite
- Agents: Go + Windows Cred Provider / Linux PAM adapters
- Deploy: Docker Compose + nginx TLS

## Documentation

- [Architecture & ADRs](docs/architecture.md)
- [Threat model](docs/threat-model.md)
- [Agent protocol](docs/protocol/agent-v1.md)
- [Break-Glass](docs/break-glass.md)
- [OpenAPI](docs/api/openapi.yaml)
- [Implementation status](docs/IMPLEMENTATION_STATUS.md)

## Version

See [VERSION](VERSION).
