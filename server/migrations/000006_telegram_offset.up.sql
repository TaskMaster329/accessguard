CREATE TABLE IF NOT EXISTS telegram_provider_state (
  provider_id   uuid PRIMARY KEY REFERENCES notification_providers(id) ON DELETE CASCADE,
  update_offset bigint NOT NULL DEFAULT 0,
  updated_at    timestamptz NOT NULL DEFAULT now()
);
