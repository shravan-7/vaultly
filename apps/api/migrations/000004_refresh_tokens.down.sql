-- Drop refresh_tokens table
DROP INDEX IF EXISTS refresh_tokens_expires_at_idx;
DROP INDEX IF EXISTS refresh_tokens_user_id_idx;
DROP INDEX IF EXISTS refresh_tokens_token_hash_idx;
DROP TABLE IF EXISTS refresh_tokens;
