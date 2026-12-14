-- Trash purge (Slice 6.5, ADR-059). The app role can't delete a secret
-- (ADR-039); secrets in the trash longer than the retention are deleted
-- through this one function, owned by the owner role (who runs the
-- migrations) and executable only by vaultly_app (app-role.sql grants it).
--
-- It deletes only secrets trashed longer ago than older_than, and refuses
-- anything under a day, so a compromised app can't use it to empty the
-- trash early. Each purged secret leaves a 'secret.purged' audit entry; its
-- versions and share links go with it (ON DELETE CASCADE), and its earlier
-- audit history stays (the audit log is never purged by this).
--
-- SKIP LOCKED: a secret being restored right now is left for the next run,
-- and a restore waiting on a purged row then finds nothing to restore.
CREATE FUNCTION purge_trashed_secrets(older_than interval, batch_size integer)
RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $$
DECLARE
    purged integer;
BEGIN
    IF older_than IS NULL OR older_than < interval '1 day' THEN
        RAISE EXCEPTION 'purge_trashed_secrets: older_than must be at least 1 day'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    IF batch_size IS NULL OR batch_size < 1 OR batch_size > 1000 THEN
        RAISE EXCEPTION 'purge_trashed_secrets: batch_size must be 1-1000'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    WITH due AS (
        SELECT s.id, s.workspace_id, s.label, s.deleted_at
        FROM public.secrets s
        WHERE s.status = 'trashed'
          AND s.deleted_at < now() - older_than
        ORDER BY s.deleted_at, s.id
        LIMIT batch_size
        FOR UPDATE SKIP LOCKED
    ), recorded AS (
        INSERT INTO public.audit_logs (workspace_id, actor_email, action, resource_type, resource_id, resource_label, metadata)
        SELECT due.workspace_id, 'system', 'secret.purged', 'secret', due.id, due.label,
               jsonb_build_object('trashedAt', due.deleted_at)
        FROM due
        RETURNING resource_id
    )
    DELETE FROM public.secrets s
    USING recorded
    WHERE s.id = recorded.resource_id;
    GET DIAGNOSTICS purged = ROW_COUNT;
    RETURN purged;
END;
$$;

REVOKE ALL ON FUNCTION purge_trashed_secrets(interval, integer) FROM PUBLIC;
