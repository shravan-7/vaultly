DROP TABLE IF EXISTS user_backup_codes;
ALTER TABLE users
    DROP COLUMN IF EXISTS totp_last_step,
    DROP COLUMN IF EXISTS totp_pending_secret_enc;
