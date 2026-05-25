-- password_resets stores temporary tokens for password reset flow
-- Tokens are single-use and expire after a short TTL (default 1 hour)
CREATE TABLE password_resets (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash  TEXT        NOT NULL,                   -- SHA-256 hash of the opaque token
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,                            -- NULL = not yet used

    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX password_resets_token_hash_idx ON password_resets (token_hash);
CREATE INDEX password_resets_user_id_idx           ON password_resets (user_id);
CREATE INDEX password_resets_expires_at_idx        ON password_resets (expires_at)
    WHERE used_at IS NULL;  -- Only index active pending tokens for cleanup
