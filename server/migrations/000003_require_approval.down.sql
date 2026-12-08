ALTER TABLE security_settings DROP COLUMN IF EXISTS require_login_approval;
ALTER TABLE devices DROP COLUMN IF EXISTS require_approval;
