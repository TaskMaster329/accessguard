DROP INDEX IF EXISTS agent_releases_version_os_uidx;
-- Cannot safely restore UNIQUE(version) if duplicate versions per OS exist.
