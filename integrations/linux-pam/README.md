# Linux PAM — AccessGuard

**Status: implemented (thin adapter)**

Полная раскатка агента + PAM: [docs/linux-agent.md](../../docs/linux-agent.md).

## Behavior

1. PAM stack authenticates password via `pam_unix` (or AD/LDAP modules).
2. `pam_accessguard.so` asks the local agent over `/var/run/accessguard/agent.sock`.
3. Only agent response `APPROVED` allows success.
4. If the agent socket is unavailable → **PAM_AUTH_ERR** (fail closed).
5. Break-Glass local username is approved by the agent without contacting the server.

## Example `/etc/pam.d/sshd` fragment

```
auth required pam_unix.so
auth required pam_accessguard.so auth_type=linux_ssh
account required pam_accessguard.so
```

Place `pam_accessguard` **after** successful credential verification modules.

## Build

```bash
make
sudo make install
```

## Tests

See `tests/test_fail_closed.sh`.
