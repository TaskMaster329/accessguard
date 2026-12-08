# Test matrix (§17)

| # | Scenario | Coverage |
|---|----------|----------|
| 1 | Server unavailable → deny | PAM fail-closed script; agentcore `ERROR`; CP IPC connect fail |
| 2 | Server restart mid-request | Long-poll reconnect; expire worker |
| 3 | Client lost connection while waiting | Fail closed TIMEOUT/ERROR |
| 4 | Approve after TTL | Decide converts to EXPIRED |
| 5 | Parallel duplicate requests | UNIQUE(device_id, session_id) |
| 6 | Double decide | UNIQUE approval_decisions.request_id |
| 7 | Old client + new server | protocol v1 compatibility |
| 8 | New client + supported old server | min version policy |
| 9 | Interrupted update | checksum verify before install |
| 10 | Admin lost access | recovery codes |
| 11 | Telegram down, SMTP works | ADR-001 fallback |
| 12 | Both channels down | PENDING until TTL → deny |
| 13 | Revoked device auth | withDevice rejects |
| 14 | Stolen identity | token fingerprint mismatch |

Automated now: crypto, notify fallback rules, approval terminal states, agent fail-closed unit tests, PAM socket absence script.
