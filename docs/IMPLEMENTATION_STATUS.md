# Implementation status

| Stage | Status | Notes |
|-------|--------|-------|
| 1 Architecture | done | docs, OpenAPI, migrations, compose skeleton |
| 2 Backend | done | auth, RBAC, devices, users, approval, notify ADR-001, audit, health/metrics |
| 3 Admin UI | done | React SPA pages + i18n ru/en |
| 4 Agents | done | agentcore, Windows TCP IPC, Linux Unix socket, enroll/heartbeat/fail-closed |
| 5 Integrations | partial/honest | PAM C module + Windows CP IPC gate implemented; RADIUS/OIDC = planned |
| 6 Updates | done | check/download/checksum path + docs; signing workflow documented |
| 7 Break-Glass | done | local bypass, JSONL queue, sync API, admin recovery codes |
| 8 Finalize | done | unit tests, scripts, security-review checklist |

## Remaining hardening (not blockers for architecture completeness)

- Full COM Credential Provider tile UI registration packaging for enterprise MSI
- Terminate mTLS at nginx with device client certs (token auth works in v0.1)
- End-to-end Compose CI with Postgres for API integration tests
- Node/npm not present on this build host — frontend build via Docker
