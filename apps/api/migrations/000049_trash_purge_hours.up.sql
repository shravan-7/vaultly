-- The trash purge's least age is 24 hours, not a day. Days are counted in the
-- session's time zone, and any role may set one where a day is hours long, or
-- ends in the future: the app's role could purge a secret trashed a moment
-- ago (found in the review of Slice 10.4; the audit purge counts hours too).
-- Otherwise as in 000034. CREATE OR REPLACE keeps the grants.
CREATE OR REPLACE FUNCTION purge_trashed_secrets(older_than interval, batch_size integer)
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
    IF cutoff IS NULL OR cutoff > now() - interval '24 hours' THEN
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
