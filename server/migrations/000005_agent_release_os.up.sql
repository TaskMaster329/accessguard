ALTER TABLE agent_releases DROP CONSTRAINT IF EXISTS agent_releases_version_key;
CREATE UNIQUE INDEX IF NOT EXISTS agent_releases_version_os_uidx
  ON agent_releases (version, os_family);
