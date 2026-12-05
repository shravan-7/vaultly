-- Immutable version history for each secret (Slice 1.4, ADR-032). The
-- sensitive fields are one AES-256-GCM sealed JSON blob per version
-- (ADR-002), bound to the secret's id as associated data.
CREATE TABLE secret_versions (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    secret_id       UUID        NOT NULL REFERENCES secrets (id) ON DELETE CASCADE,
    workspace_id    UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,

    version_number  INT         NOT NULL CHECK (version_number >= 1),
    version_label   TEXT,                               -- optional human-readable tag (e.g. "pre-rotation")

    -- base64(12-byte nonce || ciphertext || tag)
    fields_enc      TEXT        NOT NULL,

    created_by      UUID        NOT NULL REFERENCES users (id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
    -- No updated_at or deleted_at: versions are immutable and never deleted individually.
);

-- Sequential version numbers per secret
CREATE UNIQUE INDEX secret_versions_number_unique_idx
    ON secret_versions (secret_id, version_number);

CREATE INDEX secret_versions_secret_id_idx    ON secret_versions (secret_id);
CREATE INDEX secret_versions_workspace_id_idx ON secret_versions (workspace_id);

-- Back-reference from secrets to their current version. Deferred, so a secret
-- and its first version can be inserted in either order in one transaction.
ALTER TABLE secrets
    ADD CONSTRAINT secrets_current_version_id_fk
    FOREIGN KEY (current_version_id)
    REFERENCES secret_versions (id)
    ON DELETE SET NULL
    DEFERRABLE INITIALLY DEFERRED;
