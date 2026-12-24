-- Deleted vaults are really deleted (ADR-085). A deleted vault, and the vaults
-- of a deleted workspace, can be restored for TRASH_RETENTION_DAYS; then the
-- worker's nightly purge deletes them with everything in them. Before this
-- their secrets stayed in the database, encrypted, for good.
--
-- The app role can't delete a secret (ADR-039), so this is one owner-defined
-- function, as purge_trashed_secrets is: see 000034 and 000049 for why it
-- checks the cutoff and counts hours. Each secret leaves a 'secret.purged'
-- audit entry and each vault a 'vault.purged' one. A deleted workspace's own
-- row and its audit log stay.
--
-- SKIP LOCKED, on the vault and its workspace: one being restored right now is
-- left for the next run.
CREATE FUNCTION purge_deleted_vaults(older_than interval, batch_size integer)
RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $$
DECLARE
    cutoff timestamptz;
    due uuid[];
BEGIN
    cutoff := now() - older_than;
    IF cutoff IS NULL OR cutoff > now() - interval '24 hours' THEN
        RAISE EXCEPTION 'purge_deleted_vaults: older_than must be at least 1 day'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    IF batch_size IS NULL OR batch_size < 1 OR batch_size > 100 THEN
        RAISE EXCEPTION 'purge_deleted_vaults: batch_size must be 1-100'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    SELECT array_agg(d.id) INTO due
    FROM (SELECT v.id
          FROM public.vaults v
          JOIN public.workspaces w ON w.id = v.workspace_id
          WHERE (v.deleted_at < cutoff OR w.deleted_at < cutoff)
            -- Its row goes with the vault, and names the file to delete: the
            -- export purge has to go first.
            AND NOT EXISTS (SELECT 1 FROM public.vault_exports e WHERE e.vault_id = v.id)
          ORDER BY v.id
          LIMIT batch_size
          FOR UPDATE OF v, w SKIP LOCKED) d;
    IF due IS NULL THEN
        RETURN 0;
    END IF;

    INSERT INTO public.audit_logs (workspace_id, actor_email, action, resource_type, resource_id, resource_label, metadata)
    SELECT s.workspace_id, 'system', 'secret.purged', 'secret', s.id, s.label,
           jsonb_build_object('vaultId', s.vault_id)
    FROM public.secrets s
    WHERE s.vault_id = ANY (due);
    INSERT INTO public.audit_logs (workspace_id, actor_email, action, resource_type, resource_id, resource_label, metadata)
    SELECT v.workspace_id, 'system', 'vault.purged', 'vault', v.id, v.name,
           jsonb_build_object('secretCount', (SELECT count(*) FROM public.secrets s WHERE s.vault_id = v.id))
    FROM public.vaults v
    WHERE v.id = ANY (due);

    -- These two don't cascade from their vault.
    DELETE FROM public.access_requests WHERE vault_id = ANY (due);
    DELETE FROM public.vault_memberships WHERE vault_id = ANY (due);
    DELETE FROM public.vaults WHERE id = ANY (due);
    RETURN cardinality(due);
END;
$$;

REVOKE ALL ON FUNCTION purge_deleted_vaults(interval, integer) FROM PUBLIC;

-- The purge trusts deleted_at, so the app role must not be able to backdate
-- it, as for a trashed secret (secrets_trash_time, 000034).
CREATE FUNCTION deleted_time() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF pg_has_role(current_user, (SELECT relowner FROM pg_class WHERE oid = TG_RELID), 'USAGE')
       AND pg_has_role(session_user, (SELECT relowner FROM pg_class WHERE oid = TG_RELID), 'USAGE') THEN
        RETURN NEW; -- the owner (migrations, repairs, tests) sets it as it likes
    END IF;
    IF NEW.deleted_at IS NULL THEN
        RETURN NEW;
    ELSIF TG_OP = 'UPDATE' AND OLD.deleted_at IS NOT NULL THEN
        NEW.deleted_at := OLD.deleted_at;
    ELSE
        NEW.deleted_at := clock_timestamp();
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER vaults_deleted_time
    BEFORE INSERT OR UPDATE OF deleted_at ON vaults
    FOR EACH ROW EXECUTE FUNCTION deleted_time();
CREATE TRIGGER workspaces_deleted_time
    BEFORE INSERT OR UPDATE OF deleted_at ON workspaces
    FOR EACH ROW EXECUTE FUNCTION deleted_time();

-- Nor may it get around that by moving something live into a vault deleted
-- long ago, or a vault into a workspace that was. A vault never changes
-- workspace; a secret moves only to a live vault of its own.
CREATE FUNCTION tenancy_fixed() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.workspace_id IS DISTINCT FROM OLD.workspace_id THEN
        RAISE EXCEPTION '%: workspace_id never changes', TG_TABLE_NAME
            USING ERRCODE = 'restrict_violation';
    END IF;
    IF TG_TABLE_NAME <> 'secrets' THEN
        RETURN NEW; -- a vault: it has no vault_id to look at
    END IF;
    IF NEW.vault_id IS DISTINCT FROM OLD.vault_id THEN
        -- FOR SHARE: the vault can't be deleted until this commits.
        PERFORM 1 FROM vaults
        WHERE id = NEW.vault_id AND workspace_id = NEW.workspace_id AND deleted_at IS NULL
        FOR SHARE;
        IF NOT FOUND THEN
            RAISE EXCEPTION 'secrets: vault_id must be a live vault of the workspace'
                USING ERRCODE = 'restrict_violation';
        END IF;
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER vaults_tenancy_fixed
    BEFORE UPDATE OF workspace_id ON vaults
    FOR EACH ROW EXECUTE FUNCTION tenancy_fixed();
CREATE TRIGGER secrets_tenancy_fixed
    BEFORE UPDATE OF workspace_id, vault_id ON secrets
    FOR EACH ROW EXECUTE FUNCTION tenancy_fixed();
