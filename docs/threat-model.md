# Threat Model

## Assets

- Approval decisions (allow/deny)
- Device identities (mTLS keys/certs)
- Admin sessions and RBAC bindings
- Notification provider secrets
- Break-Glass credentials (device-local)
- Audit trail integrity
- Update packages authenticity

## Trust boundaries

1. Protected host (agent + OS adapters) ↔ Central server
2. Central server ↔ External notification providers
3. Admin browser ↔ Admin API
4. Break-Glass local path (no server)

## Threats and controls

| ID | Threat | Control |
|----|--------|---------|
| T1 | Replay of old APPROVED | `session_id`/`nonce`, TTL, single final decision, binding to device |
| T2 | Stolen device cert | Device revoke/disable; mTLS; short-lived sessions |
| T3 | Enrollment token theft | One-time token, short TTL, admin confirmation before credentials |
| T4 | Spoofed notification click | Server-side Approval Engine + one-time action tokens |
| T5 | Break-Glass abuse | Per-device unique creds, local+server audit, mandatory rotation |
| T6 | Admin privilege escalation | Backend RBAC on every mutation; audit |
| T7 | Malicious update package | ed25519 signature + checksum + compatibility gate |
| T8 | Fail-open on outage | Default deny (ADR-004); tests §17 |
| T9 | CSRF / XSS / SQLi | CSRF tokens, CSP, parameterized SQL |
| T10 | Brute force / flooding | Rate limits on auth, enroll, public decide |
| T11 | Cross-domain user merge | UNIQUE(source_id, external_id); explicit identity links only |
| T12 | Audit tampering | Append-only table; no UPDATE/DELETE API; privileged DB role |

## Residual risks

- Physical access + Break-Glass password compromise — mitigate with strong passwords, sealed storage, monitoring after sync.
- Compromised Telegram/SMTP account — mitigate with action tokens + server decision validation.
- Long network partition — users use Break-Glass; standard accounts remain denied.
