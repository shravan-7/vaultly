-- A link for someone without an account to send a secret into a vault, once
-- (ADR-092).
CREATE TABLE secret_requests (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    vault_id     UUID        NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    type         secret_type NOT NULL,
    label        TEXT        NOT NULL,           -- the secret's, once it's sent
    message      TEXT        NOT NULL DEFAULT '', -- to whoever has the link
    token_hash   TEXT        NOT NULL UNIQUE,    -- SHA-256 (hex); the token itself is never stored
    created_by   UUID        NOT NULL REFERENCES users (id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    withdrawn_at TIMESTAMPTZ,
    answered_at  TIMESTAMPTZ
);
CREATE INDEX secret_requests_open_idx ON secret_requests (workspace_id, created_at DESC)
    WHERE withdrawn_at IS NULL AND answered_at IS NULL;
CREATE INDEX secret_requests_vault_idx ON secret_requests (vault_id);
CREATE INDEX secret_requests_expires_idx ON secret_requests (expires_at);

ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_chk,
    ADD CONSTRAINT notifications_kind_chk CHECK (kind IN (
        'access_requested', 'access_decided', 'access_expiring', 'secret_expiring', 'secret_rotation_due',
        'secret_received', 'workspace_invited', 'role_changed', 'two_factor_reset', 'webhook_disabled'
    ));

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultly_app') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON secret_requests TO vaultly_app;
    END IF;
END $$;
