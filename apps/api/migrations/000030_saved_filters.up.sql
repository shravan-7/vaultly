-- Saved filters (Slice 5.5): a named combination of the secret list's filters
-- (Slice 5.4), private to its owner and kept per workspace. A NULL vault_id
-- is a filter for workspace search.
CREATE TABLE saved_filters (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    user_id      UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    vault_id     UUID        REFERENCES vaults (id) ON DELETE CASCADE,
    name         TEXT        NOT NULL,
    filters      JSONB       NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT saved_filters_name_chk CHECK (char_length(name) BETWEEN 1 AND 64),
    CONSTRAINT saved_filters_filters_chk CHECK (jsonb_typeof(filters) = 'object'),
    -- One name per person per place; workspace-search filters (NULL vault)
    -- count as one place.
    CONSTRAINT saved_filters_name_key UNIQUE NULLS NOT DISTINCT (workspace_id, user_id, vault_id, name)
);

CREATE INDEX saved_filters_owner_idx ON saved_filters (workspace_id, user_id, vault_id);
