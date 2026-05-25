DROP INDEX IF EXISTS password_resets_expires_at_idx;
DROP INDEX IF EXISTS password_resets_user_id_idx;
DROP INDEX IF EXISTS password_resets_token_hash_idx;
DROP TABLE IF EXISTS password_resets;
