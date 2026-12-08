# Agent Protocol v1

Base path: `/api/v1/agent`  
Transport: HTTPS TLS 1.2+  
Auth after enrollment: mutual TLS (device certificate)

## Enrollment

1. Admin creates device + one-time enrollment token.
2. Agent: `POST /enroll` with token, hostname, OS, agent version, CSR or key material request.
3. Device enters `pending`.
4. Admin approves → server issues device certificate + device_id.
5. Agent stores credentials with restricted filesystem ACLs.

## Heartbeat

`POST /heartbeat` — agent version, OS, status, optional metrics. Updates `last_seen`.

## Approval flow

1. OS adapter (CP/PAM) asks agent to approve a login.
2. Agent: `POST /approvals` with user identity, auth_type, source_ip, `session_id` (cryptographic nonce).
3. Agent: `GET /approvals/{id}/wait?timeout=…` long poll.
4. Terminal server statuses: `APPROVED`, `DENIED`, `EXPIRED`, `CANCELLED`.
5. On network/error/timeout: agent returns **deny** to OS (fail closed). Never cache previous APPROVED for a new session.

## Break-Glass sync

`POST /break-glass/events` — batch of locally recorded events; server ACKs IDs; agent deletes only after ACK.

## Updates

1. `GET /updates/check`
2. Download from server (not third-party CDN required)
3. Verify ed25519 signature + SHA-256
4. Install → report result

## Agent config

```yaml
server_url: https://accessguard.corp.local
ca_bundle: /etc/accessguard/ca.pem
proxy_url: ""          # optional HTTP proxy
device_cert: ...
device_key: ...
enrollment_token: ...  # only during enroll
```

## Compatibility

Protocol version header: `X-AccessGuard-Protocol: 1`  
See [compatibility.md](../compatibility.md).
