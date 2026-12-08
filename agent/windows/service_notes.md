# Windows Agent Service

Install `accessguard-agent.exe` as a Windows Service (sc.exe or NSSM):

```
sc create AccessGuardAgent binPath= "C:\Program Files\AccessGuard\accessguard-agent.exe -config C:\ProgramData\AccessGuard\agent.json" start= auto
sc description AccessGuardAgent "AccessGuard approval agent"
sc start AccessGuardAgent
```

IPC listens on `127.0.0.1:27321` for the Credential Provider.
Config and secrets under `C:\ProgramData\AccessGuard` with ACL limited to SYSTEM and Administrators.
