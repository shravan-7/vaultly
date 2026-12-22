-- Audit streaming and retention (Slice 10.4, ADR-076).
--
-- Streaming: while it's on, every audit entry, a workspace's or the
-- instance's, is queued in its own transaction, and the worker deletes it
-- from the queue once the collector has it. The worker turns it on and off
-- with set_audit_stream, from its configuration, when it starts.
CREATE TABLE audit_stream (
    only_row BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (only_row),
    enabled  BOOLEAN NOT NULL DEFAULT FALSE
);
INSERT INTO audit_stream DEFAULT VALUES;

CREATE TABLE audit_stream_queue (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    audit_log_id    UUID REFERENCES audit_logs (id) ON DELETE CASCADE,
    instance_log_id UUID REFERENCES instance_audit_logs (id) ON DELETE CASCADE,
    CONSTRAINT audit_stream_queue_one_entry CHECK (num_nonnulls(audit_log_id, instance_log_id) = 1)
);
CREATE INDEX audit_stream_queue_audit_idx ON audit_stream_queue (audit_log_id);
CREATE INDEX audit_stream_queue_instance_idx ON audit_stream_queue (instance_log_id);

-- SECURITY DEFINER: the instance log is also written by roles that hold no
-- grant here.
CREATE FUNCTION queue_audit_stream() RETURNS trigger
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $$
BEGIN
    IF (SELECT s.enabled FROM public.audit_stream s) THEN
        IF TG_TABLE_NAME = 'audit_logs' THEN
            INSERT INTO public.audit_stream_queue (audit_log_id) VALUES (NEW.id);
        ELSE
            INSERT INTO public.audit_stream_queue (instance_log_id) VALUES (NEW.id);
        END IF;
    END IF;
    RETURN NULL;
END;
$$;

CREATE TRIGGER audit_logs_queue_stream
    AFTER INSERT ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION queue_audit_stream();
CREATE TRIGGER instance_audit_logs_queue_stream
    AFTER INSERT ON instance_audit_logs
    FOR EACH ROW EXECUTE FUNCTION queue_audit_stream();

-- The switch, as a function so that using it leaves a record: whoever has the
-- app's credentials can't stop the stream unseen. Returns whether it changed
-- anything. What was queued goes when it's turned off, except the record of
-- that, which the collector gets if the stream comes back; the entries
-- themselves stay.
CREATE FUNCTION set_audit_stream(turn_on boolean)
RETURNS boolean
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $$
DECLARE
    was_on boolean;
    record_id uuid;
BEGIN
    IF turn_on IS NULL THEN
        RAISE EXCEPTION 'set_audit_stream: true or false'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    SELECT s.enabled INTO was_on FROM public.audit_stream s;
    IF was_on = turn_on THEN
        RETURN false;
    END IF;
    SELECT s.enabled INTO was_on FROM public.audit_stream s FOR UPDATE;
    IF was_on = turn_on THEN
        RETURN false; -- someone else just did
    END IF;
    -- Recorded while it's on either way, so the record is queued too.
    IF turn_on THEN
        UPDATE public.audit_stream SET enabled = true;
        INSERT INTO public.instance_audit_logs (actor_label, action) VALUES ('system', 'audit_stream.enabled');
    ELSE
        INSERT INTO public.instance_audit_logs (actor_label, action) VALUES ('system', 'audit_stream.disabled')
        RETURNING id INTO record_id;
        UPDATE public.audit_stream SET enabled = false;
        DELETE FROM public.audit_stream_queue q WHERE q.instance_log_id IS DISTINCT FROM record_id;
    END IF;
    RETURN true;
END;
$$;
REVOKE ALL ON FUNCTION set_audit_stream(boolean) FROM PUBLIC;

-- Retention: the purge door (000012, 000016) opens a second way, for
-- purge_audit_logs below and nothing else. The app's login role still can't
-- delete an entry itself.
--   * current_user is the owner: the statement is run by an owner-defined
--     function, or by a foreign key's cascade;
--   * pg_trigger_depth() = 1 rules the cascade out: its DELETE is issued by
--     a trigger, so this one is nested. purge_audit_logs is the only
--     owner-defined function that deletes from audit_logs;
--   * the entry is over 30 days old, whatever the function was asked.
--     In hours: days are counted in the session's time zone, which any role
--     may set to one where 30 of them are 16.
CREATE OR REPLACE FUNCTION audit_logs_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    table_owner oid := (SELECT relowner FROM pg_class WHERE oid = TG_RELID);
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF pg_trigger_depth() > 1
           AND NEW.actor_id IS NULL AND OLD.actor_id IS NOT NULL
           AND ROW(NEW.id, NEW.workspace_id, NEW.actor_email, NEW.action, NEW.resource_type,
                   NEW.resource_id, NEW.resource_label, NEW.ip_address, NEW.user_agent,
                   NEW.metadata, NEW.created_at)
               IS NOT DISTINCT FROM
               ROW(OLD.id, OLD.workspace_id, OLD.actor_email, OLD.action, OLD.resource_type,
                   OLD.resource_id, OLD.resource_label, OLD.ip_address, OLD.user_agent,
                   OLD.metadata, OLD.created_at) THEN
            RETURN NEW;
        END IF;
        RAISE EXCEPTION 'audit_logs is append-only: % is not allowed', TG_OP
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF coalesce(current_setting('vaultly.audit_purge', true), '') = 'on'
       AND pg_has_role(current_user, table_owner, 'USAGE') THEN
        IF pg_has_role(session_user, table_owner, 'USAGE') THEN
            RETURN CASE WHEN TG_LEVEL = 'ROW' THEN OLD ELSE NULL END;
        END IF;
        IF TG_OP = 'DELETE' AND pg_trigger_depth() = 1 THEN
            IF OLD.created_at < now() - interval '720 hours' THEN
                RETURN OLD;
            END IF;
        END IF;
    END IF;
    RAISE EXCEPTION 'audit_logs is append-only: % is not allowed', TG_OP
        USING ERRCODE = 'insufficient_privilege';
END;
$$;

-- Deletes up to batch_size entries older than older_than, oldest first, and
-- returns how many. Refuses under 30 days. While streaming is on, entries
-- still to be streamed wait until they have been. What each call deleted is
-- recorded in the instance audit log, which has no retention, so batches may
-- be large: a first purge of millions shouldn't bury that log.
CREATE FUNCTION purge_audit_logs(older_than interval, batch_size integer)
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
REVOKE ALL ON FUNCTION purge_audit_logs(interval, integer) FROM PUBLIC;

-- Granted here when the app role already exists, and by app-role.sql
-- otherwise.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultly_app') THEN
        GRANT EXECUTE ON FUNCTION purge_audit_logs(interval, integer), set_audit_stream(boolean) TO vaultly_app;
        -- The default privileges gave it more than it needs.
        REVOKE INSERT, UPDATE ON audit_stream, audit_stream_queue FROM vaultly_app;
        GRANT DELETE ON audit_stream_queue TO vaultly_app;
    END IF;
END $$;
