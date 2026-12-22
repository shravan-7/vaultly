-- Passkeys (Slice 12.2, ADR-082): WebAuthn credentials, as a second sign-in
-- step and as a sign-in of their own. Only public keys are here: a copy of
-- this table signs nobody in.
CREATE TABLE user_passkeys (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name             TEXT        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 64),
    credential_id    BYTEA       NOT NULL,
    public_key       BYTEA       NOT NULL,
    aaguid           BYTEA       NOT NULL,
    transports       TEXT[]      NOT NULL DEFAULT '{}',
    -- The authenticator's use counter; 0 for ones that don't count.
    sign_count       BIGINT      NOT NULL DEFAULT 0,
    -- Whether it can be, and is, synced between the person's devices.
    backup_eligible  BOOLEAN     NOT NULL,
    backed_up        BOOLEAN     NOT NULL,
    -- Set when the account's password changes: until it's used as the second
    -- step after the new password, it doesn't sign in alone.
    needs_password   BOOLEAN     NOT NULL DEFAULT false,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at     TIMESTAMPTZ
);

CREATE INDEX user_passkeys_user_idx ON user_passkeys (user_id);
CREATE UNIQUE INDEX user_passkeys_credential_idx ON user_passkeys (credential_id);

-- Whether the account has one, beside totp_enabled and email_otp_enabled:
-- every request of an owner or admin asks (ADR-052). Kept by the same
-- transactions that add and remove passkeys, under the user's row lock.
ALTER TABLE users ADD COLUMN passkeys_enabled BOOLEAN NOT NULL DEFAULT false;
