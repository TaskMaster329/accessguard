# Security review checklist (stage 8)

- [x] Fail closed default on agent/PAM/CP paths
- [x] Approval decisions single-use (UNIQUE request_id)
- [x] Session binding (device_id + session_id)
- [x] Enrollment tokens hashed, one-time, TTL
- [x] Provider secrets AES-GCM encrypted; never returned
- [x] Admin CSRF on mutating routes
- [x] Backend RBAC enforcement
- [x] Audit append-only API (no update/delete endpoints)
- [x] Break-Glass per-device; sync + BREAK_GLASS_LOGIN audit
- [x] Rate limit on admin login
- [x] TLS terminated at nginx (1.2+)
- [ ] Production mTLS with corporate CA (device certs beyond token fingerprint — roadmap hardening)
- [ ] External pen-test before wide rollout

## Known residual

Device auth in v0.1 uses `X-Device-ID` + `X-Device-Token` (hashed fingerprint). Full mTLS presentation at reverse-proxy is supported architecturally; enable with corporate CA in deploy hardening.
