-- Account self-service (Slice 7.2, ADR-062).
--
-- An email change waits here until the new address proves it's theirs: the
-- link goes to new_email, and only following it moves users.email. Like the
-- other single-use tokens, only the token's SHA-256 is stored.
CREATE TABLE email_change_tokens (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    new_email   CITEXT      NOT NULL,
    token_hash  TEXT        NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,                            -- NULL = not yet used
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX email_change_tokens_token_hash_idx ON email_change_tokens (token_hash);
CREATE INDEX email_change_tokens_user_id_idx           ON email_change_tokens (user_id);
