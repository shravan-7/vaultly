-- Revert access-token revocation (ADR-024).
ALTER TABLE users DROP COLUMN IF EXISTS access_tokens_revoked_at;

DROP INDEX IF EXISTS revoked_access_tokens_user_id_idx;
DROP INDEX IF EXISTS revoked_access_tokens_expires_at_idx;
DROP TABLE IF EXISTS revoked_access_tokens;
