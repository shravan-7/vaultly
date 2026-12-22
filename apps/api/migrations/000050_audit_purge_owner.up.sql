-- purge_audit_logs without a SET clause on the function (Slice 11.3): creating
-- one for a setting of our own needs a superuser, which the owner isn't on a
-- managed Postgres, so 000047 failed there. That migration now creates the
-- function this way too; this one brings databases that have the old one to the
-- same definition. What it does is unchanged.
CREATE OR REPLACE FUNCTION purge_audit_logs(older_than interval, batch_size integer)
RETURNS integer
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $$
DECLARE
    purged integer;
    -- Checked as a time, not as an interval: '1 month -31 days' compares as
    -- longer than it is (000034).
    cutoff timestamptz := now() - older_than;
    streaming boolean := (SELECT s.enabled FROM public.audit_stream s);
    door text := coalesce(current_setting('vaultly.audit_purge', true), '');
BEGIN
    IF cutoff IS NULL OR cutoff > now() - interval '720 hours' THEN
        RAISE EXCEPTION 'purge_audit_logs: older_than must be at least 30 days'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    IF batch_size IS NULL OR batch_size < 1 OR batch_size > 100000 THEN
        RAISE EXCEPTION 'purge_audit_logs: batch_size must be 1-100000'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;

    -- Not a SET clause on the function: creating one needs a superuser, which
    -- the owner isn't on a managed Postgres. An error undoes it as well.
    PERFORM set_config('vaultly.audit_purge', 'on', true);
    DELETE FROM public.audit_logs a
    WHERE a.id IN (
        SELECT l.id FROM public.audit_logs l
        WHERE l.created_at < cutoff
          AND NOT (streaming AND EXISTS (SELECT 1 FROM public.audit_stream_queue q WHERE q.audit_log_id = l.id))
        ORDER BY l.created_at
        LIMIT batch_size
        FOR UPDATE SKIP LOCKED
    );
    GET DIAGNOSTICS purged = ROW_COUNT;
    PERFORM set_config('vaultly.audit_purge', door, true);
    IF purged > 0 THEN
        INSERT INTO public.instance_audit_logs (actor_label, action, metadata)
        VALUES ('system', 'audit_log.purged', jsonb_build_object('entries', purged, 'before', cutoff));
    END IF;
    RETURN purged;
END;
$$;
