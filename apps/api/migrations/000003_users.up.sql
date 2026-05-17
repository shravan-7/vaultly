-- Create users table
CREATE TABLE users (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    email               CITEXT      NOT NULL,
    password_hash       TEXT,                           -- NULL for OAuth-only accounts
    full_name           TEXT        NOT NULL DEFAULT '',
    avatar_url          TEXT,

    -- Email verification
    email_verified_at   TIMESTAMPTZ,                    -- NULL = not yet verified

    -- TOTP 2FA
    totp_secret_enc     TEXT,                           -- AES-256-GCM encrypted TOTP secret; NULL if not set up
    totp_enabled        BOOLEAN     NOT NULL DEFAULT FALSE,

    -- Email OTP 2FA
    email_otp_enabled   BOOLEAN     NOT NULL DEFAULT FALSE,

    -- Email OTP lockout
    email_otp_attempts  INT         NOT NULL DEFAULT 0,
    email_otp_locked_until TIMESTAMPTZ,                 -- NULL = not locked

    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ                     -- soft delete
);

-- Indexes
CREATE UNIQUE INDEX users_email_unique_idx
    ON users (email)
    WHERE deleted_at IS NULL;

CREATE INDEX users_deleted_at_idx ON users (deleted_at);
