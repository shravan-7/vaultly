-- Workspace invitations (Slice 2.5, ADR-043): an owner or admin invites an
-- email address with a role; whoever holds that verified address accepts and
-- becomes a member. Rows are never deleted: cancelling sets revoked_at,
-- accepting sets accepted_at, so the history of who invited whom stays.

CREATE TABLE workspace_invites (
    id            UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID            NOT NULL REFERENCES workspaces (id),
    email         CITEXT          NOT NULL,                -- the address the invite is for
    role          workspace_role  NOT NULL,
    token_hash    TEXT            NOT NULL,                -- SHA-256 of the emailed token (ADR-011)
    invited_by    UUID            NOT NULL REFERENCES users (id),
    expires_at    TIMESTAMPTZ     NOT NULL,
    accepted_at   TIMESTAMPTZ,
    accepted_by   UUID            REFERENCES users (id),
    revoked_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ     NOT NULL DEFAULT now(),

    -- Nobody is invited as owner: ownership only moves by transfer (2.7).
    CONSTRAINT workspace_invites_role_chk CHECK (role <> 'owner'),
    -- An invite ends once: accepted or revoked, never both.
    CONSTRAINT workspace_invites_one_ending_chk CHECK (accepted_at IS NULL OR revoked_at IS NULL),
    CONSTRAINT workspace_invites_accepted_by_chk CHECK ((accepted_at IS NULL) = (accepted_by IS NULL))
);

CREATE UNIQUE INDEX workspace_invites_token_hash_idx ON workspace_invites (token_hash);

-- At most one open invite per address per workspace ("open": neither
-- accepted nor revoked, expired or not). Re-inviting means resending it.
CREATE UNIQUE INDEX workspace_invites_open_idx
    ON workspace_invites (workspace_id, email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;

CREATE INDEX workspace_invites_workspace_idx ON workspace_invites (workspace_id, created_at DESC);
