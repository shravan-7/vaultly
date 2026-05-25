-- email_verification_tokens stores temporary tokens for email verification flow
-- Tokens are single-use and expire after 24 hours
CREATE TABLE email_verification_tokens (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash  TEXT        NOT NULL,                   -- SHA-256 hash of the opaque token
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,                            -- NULL = not yet used

    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX email_verification_tokens_token_hash_idx ON email_verification_tokens (token_hash);
CREATE INDEX email_verification_tokens_user_id_idx           ON email_verification_tokens (user_id);
CREATE INDEX email_verification_tokens_expires_at_idx        ON email_verification_tokens (expires_at)
    WHERE used_at IS NULL;  -- Only index active pending tokens for cleanup
