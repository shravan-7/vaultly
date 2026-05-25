DROP INDEX IF EXISTS email_verification_tokens_expires_at_idx;
DROP INDEX IF EXISTS email_verification_tokens_user_id_idx;
DROP INDEX IF EXISTS email_verification_tokens_token_hash_idx;
DROP TABLE IF EXISTS email_verification_tokens;
