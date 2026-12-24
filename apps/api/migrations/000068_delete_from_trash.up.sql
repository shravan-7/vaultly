-- Deleting something from the trash for good before its time (ADR-098).
--
-- The app role can't delete a secret (ADR-039), so this is one owner-defined
-- function, with the purges' rules (000049, 000056): only what has been in
-- the trash for 24 hours, by a time the database set itself, and an audit
-- entry for each, written here. It names what to delete, in one workspace.
--
-- Returns how many of those named it deleted. The caller rolls back when
-- that's fewer than it asked for: too recent, restored meanwhile, or a vault
-- with an export, whose row names a file the export purge has to delete.
CREATE FUNCTION delete_from_trash(
    in_workspace uuid, secret_ids uuid[], vault_ids uuid[], by_user uuid, from_ip inet, with_agent text)
RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $$
DECLARE
    cutoff CONSTANT timestamptz := now() - interval '24 hours';
    actor_mail text;
    due_vaults uuid[];
    due_secrets uuid[];
BEGIN
    IF COALESCE(cardinality(secret_ids), 0) + COALESCE(cardinality(vault_ids), 0) > 200 THEN
        RAISE EXCEPTION 'delete_from_trash: at most 200 at a time'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    SELECT u.email INTO actor_mail FROM public.users u WHERE u.id = by_user;
    IF actor_mail IS NULL THEN
        RAISE EXCEPTION 'delete_from_trash: no such user'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    SELECT array_agg(d.id) INTO due_vaults
    FROM (SELECT v.id
          FROM public.vaults v
          WHERE v.id = ANY (vault_ids) AND v.workspace_id = in_workspace AND v.deleted_at < cutoff
            AND NOT EXISTS (SELECT 1 FROM public.vault_exports e WHERE e.vault_id = v.id)
          ORDER BY v.id
          FOR UPDATE) d;
    SELECT array_agg(d.id) INTO due_secrets
    FROM (SELECT s.id
          FROM public.secrets s
          WHERE s.id = ANY (secret_ids) AND s.workspace_id = in_workspace
            AND s.status = 'trashed' AND s.deleted_at < cutoff
          ORDER BY s.id
          FOR UPDATE) d;

    INSERT INTO public.audit_logs (workspace_id, actor_id, actor_email, action, resource_type, resource_id, resource_label, ip_address, user_agent, metadata)
    SELECT s.workspace_id, by_user, actor_mail, 'secret.purged', 'secret', s.id, s.label, from_ip, with_agent,
           jsonb_build_object('vaultId', s.vault_id, 'trashedAt', s.deleted_at)
    FROM public.secrets s
    WHERE s.id = ANY (due_secrets) OR s.vault_id = ANY (due_vaults);
    INSERT INTO public.audit_logs (workspace_id, actor_id, actor_email, action, resource_type, resource_id, resource_label, ip_address, user_agent, metadata)
    SELECT v.workspace_id, by_user, actor_mail, 'vault.purged', 'vault', v.id, v.name, from_ip, with_agent,
           jsonb_build_object('secretCount', (SELECT count(*) FROM public.secrets s WHERE s.vault_id = v.id))
    FROM public.vaults v
    WHERE v.id = ANY (due_vaults);

    DELETE FROM public.secrets WHERE id = ANY (due_secrets);
    -- These two don't cascade from their vault.
    DELETE FROM public.access_requests WHERE vault_id = ANY (due_vaults);
    DELETE FROM public.vault_memberships WHERE vault_id = ANY (due_vaults);
    DELETE FROM public.vaults WHERE id = ANY (due_vaults);
    RETURN COALESCE(cardinality(due_secrets), 0) + COALESCE(cardinality(due_vaults), 0);
END;
$$;

REVOKE ALL ON FUNCTION delete_from_trash(uuid, uuid[], uuid[], uuid, inet, text) FROM PUBLIC;
