-- Vaults: groups of secrets inside a workspace (Slice 1.3, ADR-031).
--
-- No vault_memberships yet (Milestone 3): the workspace owner can open every
-- vault in their workspace.
CREATE TABLE vaults (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    workspace_id    UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    name            TEXT        NOT NULL,
    description     TEXT        NOT NULL DEFAULT '',
    color           TEXT        NOT NULL DEFAULT '#6366f1',   -- hex color for the UI badge
    created_by      UUID        NOT NULL REFERENCES users (id),

    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ,

    CONSTRAINT vaults_name_length_chk CHECK (char_length(btrim(name)) BETWEEN 1 AND 64),
    CONSTRAINT vaults_description_length_chk CHECK (char_length(description) <= 500),
    CONSTRAINT vaults_color_format_chk CHECK (color ~ '^#[0-9a-f]{6}$')
);

CREATE INDEX vaults_workspace_id_idx  ON vaults (workspace_id);
CREATE INDEX vaults_deleted_at_idx    ON vaults (deleted_at);

-- Unique vault name per workspace (case-insensitive, among live vaults).
CREATE UNIQUE INDEX vaults_name_workspace_unique_idx
    ON vaults (workspace_id, lower(name))
    WHERE deleted_at IS NULL;
