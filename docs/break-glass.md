# Break-Glass Recovery (ADR-003)

## Device local account

On each protected host, AccessGuard manages a dedicated local emergency account:

- Windows: local SAM account (not domain).
- Linux: local `/etc/passwd` account with controlled privileges.

Properties:

- Unique strong password per device (no shared secret across fleet).
- Not subject to Approval Engine.
- Not for daily use.
- Usage written to a local append-only event file.
- After connectivity returns, agent syncs events; server raises high-severity audit `BREAK_GLASS_LOGIN`.
- Credentials must be rotated after recovery.

## Procedure (device)

1. Confirm central Approval path is unavailable or admin access lost.
2. Sign in with the device Break-Glass account.
3. Restore network / server / notification path.
4. From Admin Panel, review `BREAK_GLASS_*` events.
5. Rotate Break-Glass password (admin action → agent command or documented local procedure).
6. Invalidate any temporary emergency changes.

## Admin Panel recovery

Separate from device Break-Glass:

- One-time recovery codes generated at bootstrap / by Super Admin.
- Stored as hashed values server-side.
- Using a recovery code creates audit event and forces password reset.
- No hidden universal backdoor.

## What is forbidden

- Universal password for all devices
- Hidden remote bypass of Approval for normal users
- Disabling OS security features to “make break-glass easier”
