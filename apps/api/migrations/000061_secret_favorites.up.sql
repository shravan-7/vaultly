-- Secrets someone keeps at hand (ADR-091). Private to them.
CREATE TABLE secret_favorites (
    workspace_id UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    user_id      UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    secret_id    UUID        NOT NULL REFERENCES secrets (id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, secret_id)
);
-- The cascade from a purged secret.
CREATE INDEX secret_favorites_secret_idx ON secret_favorites (secret_id);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultly_app') THEN
        GRANT SELECT, INSERT, DELETE ON secret_favorites TO vaultly_app;
    END IF;
END $$;
