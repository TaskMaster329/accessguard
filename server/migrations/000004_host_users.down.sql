CREATE TABLE IF NOT EXISTS device_user_bindings_old (
    device_id UUID NOT NULL REFERENCES devices(id) ON DELETE CASCADE,
    user_id   UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    PRIMARY KEY (device_id, user_id)
);

INSERT INTO device_user_bindings_old (device_id, user_id)
SELECT DISTINCT device_id, user_id FROM device_user_bindings
ON CONFLICT DO NOTHING;

DROP TABLE IF EXISTS device_user_bindings;
ALTER TABLE device_user_bindings_old RENAME TO device_user_bindings;

DROP TABLE IF EXISTS device_host_users;
