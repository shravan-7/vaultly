DROP INDEX IF EXISTS secrets_vault_updated_idx;
DROP INDEX IF EXISTS secrets_tags_trgm_idx;
DROP INDEX IF EXISTS secrets_description_trgm_idx;
DROP INDEX IF EXISTS secrets_label_trgm_idx;
DROP FUNCTION IF EXISTS secret_tags_text(TEXT[]);
-- pg_trgm stays: other objects may have come to rely on it.
