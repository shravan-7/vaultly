-- can_open_vault as 000071 made it, in PL/pgSQL. Postgres plans the body of an
-- SQL function anew in every query that calls it, which took ten times as long
-- as running it, and nearly every request asks this. PL/pgSQL keeps the plan
-- for the connection.
CREATE OR REPLACE FUNCTION can_open_vault(p_vault_id UUID, p_user_id UUID) RETURNS boolean
LANGUAGE plpgsql STABLE AS $$
BEGIN
    RETURN EXISTS (
        SELECT 1
        FROM vaults v
        JOIN workspace_memberships m
          ON m.workspace_id = v.workspace_id
         AND m.user_id = p_user_id
         AND m.removed_at IS NULL
        JOIN users u
          ON u.id = m.user_id
         AND u.disabled_at IS NULL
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
END;
$$;
