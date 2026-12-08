ALTER TABLE security_settings
  ADD COLUMN IF NOT EXISTS require_login_approval BOOLEAN NOT NULL DEFAULT true;

ALTER TABLE devices
  ADD COLUMN IF NOT EXISTS require_approval BOOLEAN NOT NULL DEFAULT true;
