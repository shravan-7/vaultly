-- Groups (ADR-090): people who get the same vaults. A group's access is held
-- as each person's own grant, marked with the group, so everything that reads
-- or ends grants covers it.
CREATE TABLE groups (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID        NOT NULL REFERENCES workspaces (id),
    name         TEXT        NOT NULL,
    created_by   UUID        NOT NULL REFERENCES users (id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ, -- rows stay for the grants that name them
    CONSTRAINT groups_name_chk CHECK (char_length(name) BETWEEN 1 AND 64)
);
CREATE UNIQUE INDEX groups_name_idx ON groups (workspace_id, lower(name)) WHERE deleted_at IS NULL;

-- Members and viewers only: owners and admins open every vault anyway.
CREATE TABLE group_members (
    group_id   UUID        NOT NULL REFERENCES groups (id),
    user_id    UUID        NOT NULL REFERENCES users (id),
    added_by   UUID        NOT NULL REFERENCES users (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, user_id)
);
CREATE INDEX group_members_user_idx ON group_members (user_id);

CREATE TABLE group_vaults (
    group_id   UUID        NOT NULL REFERENCES groups (id),
    vault_id   UUID        NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    added_by   UUID        NOT NULL REFERENCES users (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, vault_id)
);
CREATE INDEX group_vaults_vault_idx ON group_vaults (vault_id);

ALTER TABLE vault_memberships ADD COLUMN group_id UUID REFERENCES groups (id);

-- One unrevoked grant per person per vault of their own, and one per group.
DROP INDEX vault_memberships_live_idx;
CREATE UNIQUE INDEX vault_memberships_live_idx
    ON vault_memberships (vault_id, user_id)
    WHERE revoked_at IS NULL AND group_id IS NULL;
CREATE UNIQUE INDEX vault_memberships_group_idx
    ON vault_memberships (group_id, vault_id, user_id)
    WHERE revoked_at IS NULL AND group_id IS NOT NULL;
-- can_open_vault's lookup, for grants of either kind.
CREATE INDEX vault_memberships_open_idx
    ON vault_memberships (vault_id, user_id)
    WHERE revoked_at IS NULL;

-- 000020's guard: which group it came through can't change either.
CREATE OR REPLACE FUNCTION vault_memberships_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF ROW(NEW.id, NEW.workspace_id, NEW.vault_id, NEW.user_id, NEW.granted_by, NEW.created_at, NEW.group_id)
       IS DISTINCT FROM
       ROW(OLD.id, OLD.workspace_id, OLD.vault_id, OLD.user_id, OLD.granted_by, OLD.created_at, OLD.group_id) THEN
        RAISE EXCEPTION 'vault_memberships: only expires_at and revoked_at can change'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF OLD.revoked_at IS NOT NULL THEN
        RAISE EXCEPTION 'vault_memberships: a revoked grant is final'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultly_app') THEN
        GRANT SELECT, INSERT, UPDATE ON groups TO vaultly_app;
        GRANT SELECT, INSERT, UPDATE, DELETE ON group_members, group_vaults TO vaultly_app;
    END IF;
END $$;
