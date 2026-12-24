-- Vaults someone keeps at the top of their list (ADR-096). Private to them.
CREATE TABLE vault_pins (
    workspace_id UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    user_id      UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    vault_id     UUID        NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, vault_id)
);
-- The cascade from a purged vault.
CREATE INDEX vault_pins_vault_idx ON vault_pins (vault_id);

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultly_app') THEN
        GRANT SELECT, INSERT, DELETE ON vault_pins TO vaultly_app;
    END IF;
END $$;
