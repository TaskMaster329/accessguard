# AccessGuard Architecture

## Stack

| Layer | Choice | Rationale |
|-------|--------|-----------|
| Backend | Go 1.23+ | Single binary, low RAM, TLS/mTLS, long-poll, HA-ready |
| Admin UI | React + TypeScript + Vite | Maintainable SPA, i18n ru/en |
| Database | PostgreSQL 16 | Single source of truth (ADR-002) |
| Migrations | golang-migrate | Versioned SQL |
| Agent core | Go (`agentcore`) | Shared protocol logic |
| Windows auth | C++/COM Credential Provider | Documented OS API |
| Linux auth | PAM (C) + systemd | Thin PAM → Unix socket |
| Deploy | Docker Compose + nginx | Single-instance HA-ready |
| Secrets | AES-GCM + env master key; mTLS device certs | No plaintext secrets |
| Metrics | Prometheus `/metrics`, health/ready/live | Ops integration |

Modular monolith packages: `auth`, `rbac`, `devices`, `users`, `approval`, `notify`, `audit`, `updates`, `breakglass`.

## ADRs (mandatory)

### ADR-001 — Notification Routing: PRIMARY WITH FALLBACK

1. Send via user's primary channel.
2. Switch to fallback only on confirmed **Provider Unavailable** (or primary unset).
3. Do **not** fall back when the primary delivered but the user does not respond.
4. Audit every delivery attempt with status: `Delivered`, `ProviderUnavailable`, `DeliveryFailed`, `DeliveryUnknown`, `UserNotResponding`.
5. HTTP 200 from a provider is not proof the user read the message.
6. If both channels fail, request stays `PENDING` until TTL → deny (fail closed).

### ADR-002 — Single Instance, HA Ready

- v1: one API instance + PostgreSQL + Compose.
- Stateless API; critical state in PostgreSQL only.
- Shared update package volume (not container-local only).
- Idempotent approval decisions; DB advisory locks / `FOR UPDATE` for workers.
- See [ha-roadmap.md](ha-roadmap.md).

### ADR-003 — Local Break-Glass Account

- Per-device unique local emergency account.
- Independent of central server, AD, LDAP.
- Not usable via remote Approval path.
- Local audit → sync as `BREAK_GLASS_LOGIN` after reconnect.
- Rotate credentials after use. No universal backdoor.

### ADR-004 — Authentication Security Invariant

For all standard auth paths: **Fail Closed**.  
Only Break-Glass local account (ADR-003) may bypass Approval.

### ADR-005 — Priority

1. Security  
2. Correct forced auth control  
3. Reliability / recovery  
4. Backward compatibility  
5. Admin UX  
6. Performance  

## Approval lifecycle

```
PENDING → APPROVED | DENIED | EXPIRED | CANCELLED
```

Client-local outcomes when the server cannot confirm: `TIMEOUT`, `ERROR` → treat as deny.

Decision binding: `(request_id, device_id, session_id)`. Replay of old `APPROVED` is forbidden.

## Network

- Clients initiate outbound HTTPS to the central server only.
- External channels (Telegram, SMTP) are server-side only.
- Support HTTP proxy, internal DNS, corporate CA / mTLS.

## Diagram

```
Windows CP / Linux PAM
        │ local IPC / Unix socket
   Agent Service/Daemon
        │ HTTPS + mTLS (outbound)
   nginx → AccessGuard API → PostgreSQL
                │
         Telegram / SMTP
```
