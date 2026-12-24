-- Access through a group ends with groups: nothing before them can show it.
DELETE FROM vault_memberships WHERE group_id IS NOT NULL;

CREATE OR REPLACE FUNCTION vault_memberships_guard() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF ROW(NEW.id, NEW.workspace_id, NEW.vault_id, NEW.user_id, NEW.granted_by, NEW.created_at)
       IS DISTINCT FROM
       ROW(OLD.id, OLD.workspace_id, OLD.vault_id, OLD.user_id, OLD.granted_by, OLD.created_at) THEN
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

DROP INDEX vault_memberships_open_idx;
DROP INDEX vault_memberships_group_idx;
DROP INDEX vault_memberships_live_idx;
ALTER TABLE vault_memberships DROP COLUMN group_id;
CREATE UNIQUE INDEX vault_memberships_live_idx
    ON vault_memberships (vault_id, user_id)
    WHERE revoked_at IS NULL;

DROP TABLE group_vaults;
DROP TABLE group_members;
DROP TABLE groups;
