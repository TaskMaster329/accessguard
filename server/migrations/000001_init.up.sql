-- AccessGuard initial schema
CREATE EXTENSION IF NOT EXISTS "pgcrypto";

CREATE TABLE identity_sources (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind        TEXT NOT NULL CHECK (kind IN ('local','ad','ldap','windows_local','linux_local')),
    name        TEXT NOT NULL UNIQUE,
    config      JSONB NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO identity_sources (kind, name) VALUES
    ('local', 'Local'),
    ('ad', 'Active Directory'),
    ('ldap', 'LDAP'),
    ('windows_local', 'Windows Local'),
    ('linux_local', 'Linux Local');

CREATE TABLE users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    source_id       UUID NOT NULL REFERENCES identity_sources(id),
    external_id     TEXT NOT NULL,
    username        TEXT NOT NULL,
    domain          TEXT NOT NULL DEFAULT '',
    display_name    TEXT NOT NULL DEFAULT '',
    email           TEXT,
    telegram_chat_id TEXT,
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','blocked','deleted')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (source_id, external_id)
);

CREATE INDEX idx_users_username_domain ON users (username, domain);

CREATE TABLE user_identities (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    primary_user_id UUID NOT NULL REFERENCES users(id),
    linked_user_id  UUID NOT NULL REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (primary_user_id, linked_user_id),
    CHECK (primary_user_id <> linked_user_id)
);

CREATE TABLE user_groups (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE user_group_members (
    group_id    UUID NOT NULL REFERENCES user_groups(id) ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, user_id)
);

CREATE TABLE device_groups (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE devices (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                TEXT NOT NULL,
    hostname            TEXT NOT NULL DEFAULT '',
    os_family           TEXT NOT NULL DEFAULT '' CHECK (os_family IN ('','windows','linux')),
    status              TEXT NOT NULL DEFAULT 'pending'
                        CHECK (status IN ('pending','approved','rejected','disabled','revoked','offline')),
    agent_version       TEXT NOT NULL DEFAULT '',
    cert_fingerprint    TEXT,
    public_key_pem      TEXT,
    last_seen_at        TIMESTAMPTZ,
    group_id            UUID REFERENCES device_groups(id),
    enrollment_approved_at TIMESTAMPTZ,
    require_approval    BOOLEAN NOT NULL DEFAULT true,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE device_group_members (
    group_id    UUID NOT NULL REFERENCES device_groups(id) ON DELETE CASCADE,
    device_id   UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    PRIMARY KEY (group_id, device_id)
);

CREATE TABLE device_user_bindings (
    device_id   UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (device_id, user_id)
);

CREATE TABLE device_enrollment_tokens (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id       UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    token_hash      TEXT NOT NULL UNIQUE,
    expires_at      TIMESTAMPTZ NOT NULL,
    consumed_at     TIMESTAMPTZ,
    created_by      UUID,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE approval_policies (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                    TEXT NOT NULL UNIQUE,
    ttl_seconds             INT NOT NULL DEFAULT 120,
    max_notification_retries INT NOT NULL DEFAULT 2,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO approval_policies (name, ttl_seconds, max_notification_retries)
VALUES ('default', 120, 2);

CREATE TABLE approval_requests (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id             UUID REFERENCES users(id),
    device_id           UUID NOT NULL REFERENCES devices(id),
    session_id          TEXT NOT NULL,
    auth_type           TEXT NOT NULL,
    source_ip           TEXT NOT NULL DEFAULT '',
    agent_version       TEXT NOT NULL DEFAULT '',
    policy_id           UUID REFERENCES approval_policies(id),
    status              TEXT NOT NULL DEFAULT 'PENDING'
                        CHECK (status IN ('PENDING','APPROVED','DENIED','EXPIRED','CANCELLED')),
    username_hint       TEXT NOT NULL DEFAULT '',
    domain_hint         TEXT NOT NULL DEFAULT '',
    idempotency_key     TEXT,
    expires_at          TIMESTAMPTZ NOT NULL,
    decided_at          TIMESTAMPTZ,
    decided_by          TEXT,
    decision_reason     TEXT NOT NULL DEFAULT '',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (device_id, session_id)
);

CREATE INDEX idx_approval_requests_status ON approval_requests (status);
CREATE INDEX idx_approval_requests_expires ON approval_requests (expires_at) WHERE status = 'PENDING';

CREATE TABLE approval_decisions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id      UUID NOT NULL REFERENCES approval_requests(id),
    decision        TEXT NOT NULL CHECK (decision IN ('APPROVED','DENIED','EXPIRED','CANCELLED')),
    actor_type      TEXT NOT NULL, -- user, admin, system
    actor_id        TEXT NOT NULL DEFAULT '',
    reason          TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (request_id)
);

CREATE TABLE notification_providers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind            TEXT NOT NULL CHECK (kind IN ('telegram','smtp')),
    name            TEXT NOT NULL UNIQUE,
    config_enc      BYTEA NOT NULL DEFAULT ''::bytea,
    enabled         BOOLEAN NOT NULL DEFAULT true,
    last_health     TEXT NOT NULL DEFAULT 'unknown',
    last_checked_at TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE user_notification_channels (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    provider_id     UUID NOT NULL REFERENCES notification_providers(id),
    role            TEXT NOT NULL CHECK (role IN ('primary','fallback')),
    address         TEXT NOT NULL, -- chat_id or email
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (user_id, role)
);

CREATE TABLE notification_deliveries (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id      UUID NOT NULL REFERENCES approval_requests(id) ON DELETE CASCADE,
    provider_id     UUID REFERENCES notification_providers(id),
    channel_role    TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL CHECK (status IN (
                        'Delivered','ProviderUnavailable','DeliveryFailed','DeliveryUnknown','UserNotResponding'
                    )),
    detail          TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE approval_action_tokens (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id      UUID NOT NULL REFERENCES approval_requests(id) ON DELETE CASCADE,
    token_hash      TEXT NOT NULL UNIQUE,
    decision        TEXT NOT NULL CHECK (decision IN ('APPROVED','DENIED')),
    expires_at      TIMESTAMPTZ NOT NULL,
    consumed_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE permissions (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT ''
);

CREATE TABLE roles (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,
    description TEXT NOT NULL DEFAULT '',
    is_system   BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE role_permissions (
    role_id         UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    permission_id   UUID NOT NULL REFERENCES permissions(id) ON DELETE CASCADE,
    PRIMARY KEY (role_id, permission_id)
);

CREATE TABLE admin_users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email           TEXT NOT NULL UNIQUE,
    password_hash   TEXT NOT NULL,
    display_name    TEXT NOT NULL DEFAULT '',
    status          TEXT NOT NULL DEFAULT 'active' CHECK (status IN ('active','blocked')),
    must_reset_password BOOLEAN NOT NULL DEFAULT false,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE admin_role_bindings (
    admin_id        UUID NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    role_id         UUID NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    device_group_id UUID REFERENCES device_groups(id),
    PRIMARY KEY (admin_id, role_id)
);

CREATE TABLE admin_sessions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id        UUID NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    token_hash      TEXT NOT NULL UNIQUE,
    csrf_secret     TEXT NOT NULL,
    expires_at      TIMESTAMPTZ NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at      TIMESTAMPTZ,
    ip              TEXT NOT NULL DEFAULT '',
    user_agent      TEXT NOT NULL DEFAULT ''
);

CREATE TABLE admin_recovery_codes (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    admin_id        UUID NOT NULL REFERENCES admin_users(id) ON DELETE CASCADE,
    code_hash       TEXT NOT NULL UNIQUE,
    used_at         TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE audit_events (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    ts_utc          TIMESTAMPTZ NOT NULL DEFAULT now(),
    actor           TEXT NOT NULL DEFAULT '',
    action          TEXT NOT NULL,
    object          TEXT NOT NULL DEFAULT '',
    source_ip       TEXT NOT NULL DEFAULT '',
    result          TEXT NOT NULL DEFAULT '',
    correlation_id  TEXT NOT NULL DEFAULT '',
    detail          JSONB NOT NULL DEFAULT '{}'
);

CREATE INDEX idx_audit_ts ON audit_events (ts_utc DESC);
CREATE INDEX idx_audit_action ON audit_events (action);

CREATE TABLE security_settings (
    id              INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    approval_ttl_seconds INT NOT NULL DEFAULT 120,
    max_notification_retries INT NOT NULL DEFAULT 2,
    enrollment_token_ttl_minutes INT NOT NULL DEFAULT 60,
    rate_limit_login_per_min INT NOT NULL DEFAULT 20,
    min_agent_version TEXT NOT NULL DEFAULT '0.1.0',
    public_base_url TEXT NOT NULL DEFAULT '',
    require_login_approval BOOLEAN NOT NULL DEFAULT true,
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

INSERT INTO security_settings (id) VALUES (1);

CREATE TABLE agent_releases (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    version         TEXT NOT NULL UNIQUE,
    os_family       TEXT NOT NULL CHECK (os_family IN ('windows','linux')),
    checksum_sha256 TEXT NOT NULL,
    signature_b64   TEXT NOT NULL,
    min_server      TEXT NOT NULL DEFAULT '0.1.0',
    channel         TEXT NOT NULL DEFAULT 'stable',
    file_path       TEXT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE break_glass_events (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id       UUID NOT NULL REFERENCES devices(id),
    local_event_id  TEXT NOT NULL,
    username        TEXT NOT NULL,
    auth_type       TEXT NOT NULL DEFAULT '',
    result          TEXT NOT NULL DEFAULT '',
    occurred_at     TIMESTAMPTZ NOT NULL,
    received_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (device_id, local_event_id)
);

CREATE TABLE device_commands (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    device_id       UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    command         TEXT NOT NULL,
    payload         JSONB NOT NULL DEFAULT '{}',
    status          TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','acked','failed')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    acked_at        TIMESTAMPTZ
);

-- Seed permissions
INSERT INTO permissions (code, description) VALUES
 ('admin.full', 'Full administrative control'),
 ('devices.read', 'View devices'),
 ('devices.write', 'Manage devices'),
 ('users.read', 'View users'),
 ('users.write', 'Manage users'),
 ('approvals.read', 'View approval requests'),
 ('approvals.decide', 'Approve or deny requests'),
 ('providers.write', 'Manage notification providers'),
 ('settings.write', 'Change security settings'),
 ('roles.write', 'Manage roles'),
 ('audit.read', 'Read audit log'),
 ('audit.export', 'Export audit'),
 ('updates.write', 'Manage agent updates'),
 ('dashboard.read', 'View dashboard');

INSERT INTO roles (name, description, is_system) VALUES
 ('Super Admin', 'Full control', true),
 ('Administrator', 'Devices, users, requests', true),
 ('Operator', 'Decide requests', true),
 ('Auditor', 'Read-only audit', true);

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r CROSS JOIN permissions p WHERE r.name = 'Super Admin';

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code IN (
  'devices.read','devices.write','users.read','users.write',
  'approvals.read','approvals.decide','audit.read','dashboard.read'
) WHERE r.name = 'Administrator';

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code IN (
  'approvals.read','approvals.decide','dashboard.read'
) WHERE r.name = 'Operator';

INSERT INTO role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p ON p.code IN (
  'audit.read','audit.export','dashboard.read','devices.read','users.read','approvals.read'
) WHERE r.name = 'Auditor';
