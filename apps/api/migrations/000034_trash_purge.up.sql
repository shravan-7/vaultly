-- Trash purge (Slice 6.5, ADR-059). The app role can't delete a secret
-- (ADR-039); secrets in the trash longer than the retention are deleted
-- through this one function, owned by the owner role (who runs the
-- migrations) and executable only by vaultly_app (app-role.sql grants it).
--
-- It deletes only secrets trashed longer ago than older_than, and refuses
-- anything under a day, so a compromised app can't use it to empty the
-- trash faster than that. (The retention comes from the caller: such an app
-- could purge trash older than a day but inside TRASH_RETENTION_DAYS.) Each purged secret leaves a 'secret.purged' audit entry; its
-- versions and share links go with it (ON DELETE CASCADE), and its earlier
-- audit history stays (the audit log is never purged by this).
--
-- SKIP LOCKED: a secret being restored right now is left for the next run,
-- and a restore waiting on a purged row then finds nothing to restore.
--
-- The function trusts secrets.deleted_at, so the app role must not be able
-- to backdate it: the trigger below makes the database the only source of
-- that time for every role but the owner. Trashing stamps the time it's
-- written (clock_timestamp()); a trashed
-- secret keeps its stamp; anything else is NULL (the CHECK constraint
-- already ties it to status).
CREATE FUNCTION secrets_trash_time() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF pg_has_role(current_user, (SELECT relowner FROM pg_class WHERE oid = TG_RELID), 'USAGE')
       AND pg_has_role(session_user, (SELECT relowner FROM pg_class WHERE oid = TG_RELID), 'USAGE') THEN
        RETURN NEW; -- the owner (migrations, repairs, tests) sets it as it likes
    END IF;
    IF NEW.status <> 'trashed' THEN
        NEW.deleted_at := NULL;
    ELSIF TG_OP = 'UPDATE' AND OLD.status = 'trashed' THEN
        NEW.deleted_at := OLD.deleted_at;
    ELSE
        -- clock_timestamp(), not now(): now() is when the transaction
        -- began, and a transaction held open for a day would backdate it.
        NEW.deleted_at := clock_timestamp();
    END IF;
    RETURN NEW;
END;
$$;

CREATE TRIGGER secrets_trash_time
    BEFORE INSERT OR UPDATE OF status, deleted_at ON secrets
    FOR EACH ROW EXECUTE FUNCTION secrets_trash_time();

CREATE FUNCTION purge_trashed_secrets(older_than interval, batch_size integer)
RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $$
DECLARE
    purged integer;
    cutoff timestamptz;
BEGIN
    -- Checked on the cutoff the DELETE uses, not on the interval: intervals
    -- mixing months and days ('-1 month 31 days') compare as a day or more
    -- but can land on now().
    cutoff := now() - older_than;
    IF cutoff IS NULL OR cutoff > now() - interval '1 day' THEN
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
          AND s.deleted_at < cutoff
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
