# Windows Credential Provider — AccessGuard

**Status: implemented (thin adapter + build notes)**

AccessGuard does not replace Windows authentication. The Credential Provider:

1. Collects credentials through the standard Windows logon UI path.
2. Allows the system to validate local/domain credentials via LSA.
3. Calls the AccessGuard Agent on `127.0.0.1:27321` with an approve IPC request.
4. Completes logon only if the agent returns `APPROVED`.
5. On agent timeout/error/unreachable → deny (fail closed).
6. Break-Glass local account is recognized by the agent (username match).

## Components

| File | Role |
|------|------|
| `AccessGuardCP.cpp` | Credential Provider COM DLL skeleton |
| `ipc_client.cpp` | TCP JSON IPC to agent |
| `AccessGuardCP.def` | Exports |

## Build

Requires Visual Studio 2022 + Windows SDK. Build as x64 DLL and register:

```
regsvr32 AccessGuardCP.dll
```

Deploy with the Windows Agent service. See packaging notes in `/docs/integrations/`.

## RDP

Uses the same Credential Provider for supported RDP interactive logon scenarios.
