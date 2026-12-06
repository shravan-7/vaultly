-- Workspace memberships (Slice 2.3, ADR-041): who belongs to a workspace and
-- with which role. Until now the owner was the only principal
-- (workspaces.owner_id, ADR-030); every workspace now has that owner as its
-- first member, and access is decided by membership.

CREATE TABLE workspace_memberships (
    id            UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID            NOT NULL REFERENCES workspaces (id),
    user_id       UUID            NOT NULL REFERENCES users (id),
    role          workspace_role  NOT NULL,
    invited_by    UUID            REFERENCES users (id),   -- NULL for the creating owner
    joined_at     TIMESTAMPTZ     NOT NULL DEFAULT now(),
    removed_at    TIMESTAMPTZ,                             -- set when someone leaves or is removed; rows are never deleted

    CONSTRAINT workspace_memberships_removed_after_joined_chk
        CHECK (removed_at IS NULL OR removed_at >= joined_at)
);

-- One live membership per person per workspace; someone removed can be
-- invited back (a new row).
CREATE UNIQUE INDEX workspace_memberships_live_idx
    ON workspace_memberships (workspace_id, user_id)
    WHERE removed_at IS NULL;

-- At most one live owner per workspace. With the trigger below, exactly one:
-- the user workspaces.owner_id names.
CREATE UNIQUE INDEX workspace_memberships_one_owner_idx
    ON workspace_memberships (workspace_id)
    WHERE role = 'owner' AND removed_at IS NULL;

-- "Which workspaces am I in?"
CREATE INDEX workspace_memberships_user_idx
    ON workspace_memberships (user_id)
    WHERE removed_at IS NULL;

-- Every existing workspace gets its owner as a member.
INSERT INTO workspace_memberships (workspace_id, user_id, role, joined_at)
SELECT id, owner_id, 'owner', created_at
FROM workspaces;

-- 1. A membership's identity never changes: which workspace, which person,
--    who invited them and when they joined. Only the role and removed_at
--    move, and a removed membership is final (rejoining is a new row).
CREATE FUNCTION workspace_memberships_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF ROW(NEW.id, NEW.workspace_id, NEW.user_id, NEW.invited_by, NEW.joined_at)
       IS DISTINCT FROM
       ROW(OLD.id, OLD.workspace_id, OLD.user_id, OLD.invited_by, OLD.joined_at) THEN
        RAISE EXCEPTION 'workspace_memberships: only role and removed_at can change'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF OLD.removed_at IS NOT NULL THEN
        RAISE EXCEPTION 'workspace_memberships: a removed membership is final'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER workspace_memberships_guard
    BEFORE UPDATE ON workspace_memberships
    FOR EACH ROW EXECUTE FUNCTION workspace_memberships_guard();

-- 2. workspaces.owner_id and the owner membership agree: the user owner_id
--    names holds the workspace's live owner membership. Checked at commit
--    (deferred), so a workspace and its owner membership, or both sides of
--    an ownership transfer (Slice 2.7), can be written in either order.
CREATE FUNCTION workspace_owner_is_member() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    wid UUID;
BEGIN
    -- Separate branches: NEW.id is the workspace only on workspaces.
    IF TG_TABLE_NAME = 'workspaces' THEN
        wid := NEW.id;
    ELSE
        wid := NEW.workspace_id;
    END IF;
    IF NOT EXISTS (
        SELECT 1
        FROM workspaces w
        JOIN workspace_memberships m
          ON m.workspace_id = w.id
         AND m.user_id = w.owner_id
         AND m.role = 'owner'
         AND m.removed_at IS NULL
        WHERE w.id = wid
    ) THEN
        RAISE EXCEPTION 'workspace %: owner_id must hold the live owner membership', wid
            USING ERRCODE = 'check_violation';
    END IF;
    RETURN NULL;
END;
$$;

CREATE CONSTRAINT TRIGGER workspaces_owner_is_member
    AFTER INSERT OR UPDATE OF owner_id ON workspaces
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION workspace_owner_is_member();

CREATE CONSTRAINT TRIGGER workspace_memberships_owner_is_member
    AFTER INSERT OR UPDATE ON workspace_memberships
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION workspace_owner_is_member();
