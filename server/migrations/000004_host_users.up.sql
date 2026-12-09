CREATE TABLE IF NOT EXISTS device_host_users (
    device_id       UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    local_username  TEXT NOT NULL,
    uid             INT,
    reported_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (device_id, local_username)
);

CREATE TABLE IF NOT EXISTS device_user_bindings_v2 (
    device_id       UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    local_username  TEXT NOT NULL,
    user_id         UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (device_id, local_username)
);

-- Migrate old bindings (no local username) → bind by AG username match if host user exists later; keep as best-effort.
INSERT INTO device_user_bindings_v2 (device_id, local_username, user_id)
SELECT b.device_id, u.username, b.user_id
FROM device_user_bindings b
JOIN users u ON u.id = b.user_id
ON CONFLICT DO NOTHING;

DROP TABLE IF EXISTS device_user_bindings;
ALTER TABLE device_user_bindings_v2 RENAME TO device_user_bindings;

CREATE INDEX IF NOT EXISTS idx_device_user_bindings_user ON device_user_bindings(user_id);
