-- Service accounts and their tokens (Slice 8.1, ADR-065).
--
-- A service account is a users row of kind 'service', so memberships,
-- grants and the audit log's actor work unchanged. It has no password and
-- no sign-in method, an address under a reserved domain nobody can receive
-- mail at (RFC 6761: .invalid), and belongs to exactly one workspace.
ALTER TABLE users
    ADD COLUMN kind TEXT NOT NULL DEFAULT 'person',
    ADD CONSTRAINT users_kind_chk CHECK (kind IN ('person', 'service')),
    ADD CONSTRAINT users_service_no_password_chk CHECK (kind = 'person' OR password_hash IS NULL);

CREATE TABLE service_accounts (
    user_id      UUID        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    workspace_id UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    created_by   UUID        REFERENCES users (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ
);

CREATE INDEX service_accounts_workspace_idx ON service_accounts (workspace_id) WHERE deleted_at IS NULL;

-- A token is shown once; only its SHA-256 is kept (it is 256 random bits,
-- so a slow hash adds nothing). prefix is its first characters, to tell
-- tokens apart in a list.
CREATE TABLE service_account_tokens (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    service_account_id UUID        NOT NULL REFERENCES service_accounts (user_id) ON DELETE CASCADE,
    workspace_id       UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    name               TEXT        NOT NULL,
    token_hash         BYTEA       NOT NULL,
    prefix             TEXT        NOT NULL,
    expires_at         TIMESTAMPTZ,
    last_used_at       TIMESTAMPTZ,
    created_by         UUID        REFERENCES users (id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at         TIMESTAMPTZ,
    CONSTRAINT service_account_tokens_name_chk CHECK (char_length(name) BETWEEN 1 AND 100)
);

CREATE UNIQUE INDEX service_account_tokens_hash_idx ON service_account_tokens (token_hash);
CREATE INDEX service_account_tokens_account_idx ON service_account_tokens (service_account_id);

-- Nobody is invited as a reader: only service accounts hold it.
ALTER TABLE workspace_invites
    DROP CONSTRAINT workspace_invites_role_chk,
    ADD CONSTRAINT workspace_invites_role_chk CHECK (role NOT IN ('owner', 'reader'));
