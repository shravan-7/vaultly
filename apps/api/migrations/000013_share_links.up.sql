-- Share links: time-limited, optionally password-protected access to one
-- secret version for someone without a Vaultly account (Slice 1.8,
-- ADR-006, ADR-036).
CREATE TABLE share_links (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    workspace_id        UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    secret_id           UUID        NOT NULL REFERENCES secrets (id) ON DELETE CASCADE,
    secret_version_id   UUID        NOT NULL REFERENCES secret_versions (id) ON DELETE CASCADE,

    token_hash          TEXT        NOT NULL,           -- SHA-256 (hex) of the URL token; the token itself is never stored
    password_hash       TEXT,                           -- bcrypt; NULL = no password

    max_views           INT,                            -- NULL = unlimited
    view_count          INT         NOT NULL DEFAULT 0,

    expires_at          TIMESTAMPTZ NOT NULL,
    revoked_at          TIMESTAMPTZ,
    created_by          UUID        NOT NULL REFERENCES users (id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT share_links_max_views_chk CHECK (max_views IS NULL OR max_views BETWEEN 1 AND 1000),
    CONSTRAINT share_links_view_count_chk CHECK (view_count >= 0 AND (max_views IS NULL OR view_count <= max_views))
);

CREATE UNIQUE INDEX share_links_token_hash_idx ON share_links (token_hash);
CREATE INDEX share_links_workspace_id_idx      ON share_links (workspace_id, created_at DESC);
CREATE INDEX share_links_secret_id_idx         ON share_links (secret_id);
CREATE INDEX share_links_expires_at_idx        ON share_links (expires_at) WHERE revoked_at IS NULL;
