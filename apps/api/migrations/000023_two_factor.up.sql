-- TOTP two-factor authentication (Slice 4.2, ADR-049). users already has
-- totp_secret_enc and totp_enabled (000003).

-- A secret being set up is kept apart until a code confirms it, so starting
-- setup never disturbs a working authenticator. totp_last_step is the last
-- accepted 30-second step: a code is never accepted twice.
ALTER TABLE users
    ADD COLUMN totp_pending_secret_enc TEXT,
    ADD COLUMN totp_last_step          BIGINT;

-- Single-use backup codes. Each is 80 random bits, stored as its SHA-256
-- hash (high-entropy, like the app's other tokens, so a slow hash adds
-- nothing). A used code is deleted.
CREATE TABLE user_backup_codes (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash   TEXT        NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX user_backup_codes_user_idx ON user_backup_codes (user_id);
CREATE UNIQUE INDEX user_backup_codes_hash_idx ON user_backup_codes (code_hash);
