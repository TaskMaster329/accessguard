# Compatibility Matrix

| Server | Agent protocol | Windows Agent | Linux Agent | PAM | Cred Provider |
|--------|----------------|---------------|-------------|-----|---------------|
| 0.1.x  | v1             | 0.1.x         | 0.1.x       | 0.1.x | 0.1.x |

## Policy

- API is versioned under `/api/v1`. Do not remove a major while compatible clients exist.
- Server advertises `min_agent_version` and `protocol_versions`.
- Agents refuse updates that fail signature, checksum, or min_server compatibility.
- Deprecation: announce ≥ 2 minor versions before removal; document in release notes.

## Header

Clients send `X-AccessGuard-Protocol: 1` and `X-AccessGuard-Agent-Version: <semver>`.
