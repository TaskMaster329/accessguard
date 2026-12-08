# Integrations status

| Integration | Status | Mechanism | Notes |
|-------------|--------|-----------|-------|
| Windows Local Login | implemented (stage 5) | Credential Provider → Agent IPC | Fail closed |
| Windows RDP | implemented (stage 5) | Same Cred Provider path | Supported scenarios only |
| Linux Local Login | implemented (stage 5) | PAM → Unix socket | |
| Linux SSH | implemented (stage 5) | PAM (`sshd`) | |
| VPN / RADIUS | planned | RADIUS adapter | Documented stub module only until real intercept |
| Web apps (OIDC/SAML) | planned | Reverse-proxy / OIDC | Not claimed as supported until real |

Each integration directory contains its own README, build notes, and tests when implemented.
