-- As 000071 made it.
CREATE OR REPLACE FUNCTION can_open_vault(p_vault_id UUID, p_user_id UUID) RETURNS boolean
LANGUAGE sql STABLE AS $$
    SELECT EXISTS (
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
$$;
