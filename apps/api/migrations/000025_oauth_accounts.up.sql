-- Sign in with Google (Slice 4.6, ADR-053). One row per linked identity:
-- the provider's stable subject id, and the email it had when linked (for
-- display only; matching is by subject). Provider tokens aren't stored:
-- only the identity is needed, so there's nothing here to encrypt or leak.
-- An account created through Google has no password (users.password_hash
-- is NULL) until its owner sets one.
CREATE TABLE oauth_accounts (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider          oauth_provider NOT NULL,          -- enum from 000002: google, github
    provider_user_id  TEXT        NOT NULL,
    email             CITEXT      NOT NULL,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- An identity belongs to one account, and an account links one identity
    -- per provider.
    CONSTRAINT oauth_accounts_identity_key UNIQUE (provider, provider_user_id),
    CONSTRAINT oauth_accounts_user_provider_key UNIQUE (user_id, provider)
);
