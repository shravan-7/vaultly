ALTER TABLE secrets DROP CONSTRAINT IF EXISTS secrets_current_version_id_fk;
DROP TABLE IF EXISTS secret_versions;
