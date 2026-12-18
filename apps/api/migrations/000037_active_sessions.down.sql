ALTER TABLE users DROP COLUMN IF EXISTS notify_new_sign_in;
DROP TABLE IF EXISTS user_devices;
DROP INDEX IF EXISTS refresh_tokens_family_idx;
ALTER TABLE refresh_tokens DROP COLUMN IF EXISTS signed_out_at, DROP COLUMN IF EXISTS session_started_at;
