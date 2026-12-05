-- Access-token revocation (ADR-024, #45).
--
-- Access tokens are stateless RS256 JWTs. Two mechanisms let one be rejected
-- before its exp:
--
--   1. Per-token denylist: revoked_access_tokens holds the jti of each access
--      token revoked individually (logout). A row is only needed until the
--      token's own exp, after which signature validation rejects it anyway, so
--      expires_at drives the purge.
--   2. Per-user cutoff: users.access_tokens_revoked_at. Every access token for
--      that user with iat <= the cutoff is rejected (password change). It
--      revokes all outstanding tokens in one write, with no need to know their
--      jtis.

CREATE TABLE revoked_access_tokens (
    jti         UUID        PRIMARY KEY,
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at  TIMESTAMPTZ NOT NULL,                   -- the token's own exp; row is purgeable after this
    revoked_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX revoked_access_tokens_expires_at_idx ON revoked_access_tokens (expires_at);
CREATE INDEX revoked_access_tokens_user_id_idx ON revoked_access_tokens (user_id);

ALTER TABLE users
    ADD COLUMN access_tokens_revoked_at TIMESTAMPTZ;    -- NULL = no cutoff
