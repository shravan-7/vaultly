-- Secrets: plaintext metadata only (Slice 1.4, ADR-032). The sensitive
-- values live encrypted in secret_versions.
CREATE TABLE secrets (
    id                  UUID            PRIMARY KEY DEFAULT gen_random_uuid(),

    vault_id            UUID            NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    workspace_id        UUID            NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    type                secret_type     NOT NULL,

    -- Plaintext metadata (safe for display and search)
    label               TEXT            NOT NULL,
    description         TEXT            NOT NULL DEFAULT '',
    tags                TEXT[]          NOT NULL DEFAULT '{}',
    environment_tag     environment_tag NOT NULL DEFAULT 'other',

    -- Points to the latest version; FK added with secret_versions (000011).
    current_version_id  UUID,

    expires_at          TIMESTAMPTZ,                    -- NULL = no expiry
    status              secret_status   NOT NULL DEFAULT 'active',

    created_by          UUID            NOT NULL REFERENCES users (id),
    created_at          TIMESTAMPTZ     NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ     NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ,                    -- set when trashed

    CONSTRAINT secrets_label_length_chk CHECK (char_length(btrim(label)) BETWEEN 1 AND 128),
    CONSTRAINT secrets_description_length_chk CHECK (char_length(description) <= 1000),
    CONSTRAINT secrets_tags_count_chk CHECK (cardinality(tags) <= 20),
    -- Trashed exactly when deleted_at is set.
    CONSTRAINT secrets_trash_consistent_chk CHECK ((status = 'trashed') = (deleted_at IS NOT NULL))
);

CREATE INDEX secrets_vault_id_idx       ON secrets (vault_id);
CREATE INDEX secrets_workspace_id_idx   ON secrets (workspace_id);
CREATE INDEX secrets_status_idx         ON secrets (status);
CREATE INDEX secrets_expires_at_idx     ON secrets (expires_at)
    WHERE expires_at IS NOT NULL AND status = 'active';
CREATE INDEX secrets_deleted_at_idx     ON secrets (deleted_at);
CREATE INDEX secrets_tags_idx           ON secrets USING GIN (tags);
