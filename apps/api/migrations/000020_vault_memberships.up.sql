-- Vault access grants (Slice 3.1, ADR-044). Owners and admins open every
-- vault in their workspace; members and viewers open only the vaults they
-- hold a live grant for. A grant narrows a role, never widens it: a viewer
-- with a grant still can't reveal.

CREATE TABLE vault_memberships (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID        NOT NULL REFERENCES workspaces (id),
    vault_id      UUID        NOT NULL REFERENCES vaults (id),
    user_id       UUID        NOT NULL REFERENCES users (id),
    granted_by    UUID        NOT NULL REFERENCES users (id),
    expires_at    TIMESTAMPTZ,                -- NULL: permanent
    revoked_at    TIMESTAMPTZ,                -- set on revoke (and by 3.3's expiry job); rows are never deleted
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT vault_memberships_expiry_after_grant_chk
        CHECK (expires_at IS NULL OR expires_at > created_at),
    CONSTRAINT vault_memberships_revoked_after_grant_chk
        CHECK (revoked_at IS NULL OR revoked_at >= created_at)
);

-- One unrevoked grant per person per vault. Expiry can't be part of an index
-- predicate (now() isn't immutable), so an expired but unrevoked grant still
-- holds the slot: granting again replaces it (the service revokes it first).
CREATE UNIQUE INDEX vault_memberships_live_idx
    ON vault_memberships (vault_id, user_id)
    WHERE revoked_at IS NULL;

-- "Which vaults can I open?" and "revoke everything this person holds".
CREATE INDEX vault_memberships_user_idx
    ON vault_memberships (workspace_id, user_id)
    WHERE revoked_at IS NULL;

-- A grant's identity never changes; only expires_at and revoked_at move, and
-- a revoked grant is final (granting again is a new row).
CREATE FUNCTION vault_memberships_guard() RETURNS trigger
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

CREATE TRIGGER vault_memberships_guard
    BEFORE UPDATE ON vault_memberships
    FOR EACH ROW EXECUTE FUNCTION vault_memberships_guard();

-- The access check, shared by every query that decides what someone can
-- open: the user is a live owner or admin of the vault's workspace, or holds
-- a live grant (unrevoked and unexpired) for it. Expiry therefore takes
-- effect at the instant it passes, with no job involved.
CREATE FUNCTION can_open_vault(p_vault_id UUID, p_user_id UUID) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT EXISTS (
        SELECT 1
        FROM vaults v
        JOIN workspace_memberships m
          ON m.workspace_id = v.workspace_id
         AND m.user_id = p_user_id
         AND m.removed_at IS NULL
        WHERE v.id = p_vault_id
          AND (m.role IN ('owner', 'admin')
               OR EXISTS (
                   SELECT 1
                   FROM vault_memberships g
                   WHERE g.vault_id = v.id
                     AND g.user_id = p_user_id
                     AND g.revoked_at IS NULL
                     AND (g.expires_at IS NULL OR g.expires_at > now())))
    );
$$;

-- Backfill: until now every member could open every vault. Each live member
-- and viewer keeps that, as a permanent grant to every live vault from the
-- workspace owner, so nobody loses access on deploy.
INSERT INTO vault_memberships (workspace_id, vault_id, user_id, granted_by)
SELECT v.workspace_id, v.id, m.user_id, w.owner_id
FROM vaults v
JOIN workspaces w ON w.id = v.workspace_id
JOIN workspace_memberships m
  ON m.workspace_id = v.workspace_id
 AND m.removed_at IS NULL
 AND m.role IN ('member', 'viewer')
WHERE v.deleted_at IS NULL
  AND w.deleted_at IS NULL;
