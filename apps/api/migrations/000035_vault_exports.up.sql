-- Vault exports (Slice 6.6, ADR-060). A request is a row; the worker builds
-- the file, stores it (local volume or S3-compatible), and marks it ready.
-- Files and rows are deleted 7 days after the request. Nothing secret lives
-- here: the file's location, never its contents or its password.
CREATE TABLE vault_exports (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    vault_id      UUID        NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    requested_by  UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    format        TEXT        NOT NULL CHECK (format IN ('zip', 'env')),
    status        TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready', 'failed')),
    storage_key   TEXT,                                   -- set once stored
    file_name     TEXT,                                   -- what the download is called
    size_bytes    BIGINT,
    secret_count  INT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    ready_at      TIMESTAMPTZ,
    expires_at    TIMESTAMPTZ NOT NULL DEFAULT now() + interval '7 days',
    CONSTRAINT vault_exports_ready_chk CHECK ((status = 'ready') = (storage_key IS NOT NULL AND ready_at IS NOT NULL))
);

CREATE INDEX vault_exports_requester_idx ON vault_exports (vault_id, requested_by, created_at DESC);
CREATE INDEX vault_exports_expires_idx   ON vault_exports (expires_at);
-- One export at a time per person and vault.
CREATE UNIQUE INDEX vault_exports_one_pending_idx ON vault_exports (vault_id, requested_by) WHERE status = 'pending';
