-- Append-only audit log (Slice 1.7, ADR-035).
CREATE TABLE audit_logs (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    workspace_id    UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    actor_id        UUID        REFERENCES users (id) ON DELETE SET NULL,  -- NULL for system events
    actor_email     TEXT,                           -- snapshot; "system" for system events

    action          TEXT        NOT NULL,           -- e.g. "secret.viewed"
    resource_type   TEXT        NOT NULL,           -- e.g. "secret", "vault", "workspace"
    resource_id     UUID,
    resource_label  TEXT,                           -- name at the time of the event

    ip_address      INET,
    user_agent      TEXT,
    metadata        JSONB       NOT NULL DEFAULT '{}',

    created_at      TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
    -- No updated_at, no deleted_at: rows are never changed.
);

-- Keyset pagination: newest first, id as the tie-breaker.
CREATE INDEX audit_logs_workspace_time_idx ON audit_logs (workspace_id, created_at DESC, id DESC);
CREATE INDEX audit_logs_actor_id_idx       ON audit_logs (workspace_id, actor_id);
CREATE INDEX audit_logs_resource_idx       ON audit_logs (workspace_id, resource_type, resource_id);
CREATE INDEX audit_logs_action_idx         ON audit_logs (workspace_id, action);

-- Append-only, enforced by the database for every role (including the
-- table's owner, which REVOKE alone can't restrain):
--   * UPDATE is refused, except the FK's own ON DELETE SET NULL of actor_id
--     (a deleted user's rows keep their actor_email snapshot);
--   * DELETE and TRUNCATE are refused unless the session explicitly set
--     vaultly.audit_purge = 'on' (SET LOCAL, inside a transaction): the one
--     deliberate door, for retention jobs and test resets.
CREATE FUNCTION audit_logs_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF NEW.actor_id IS NULL AND OLD.actor_id IS NOT NULL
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
    IF coalesce(current_setting('vaultly.audit_purge', true), '') = 'on' THEN
        RETURN CASE WHEN TG_LEVEL = 'ROW' THEN OLD ELSE NULL END;
    END IF;
    RAISE EXCEPTION 'audit_logs is append-only: % is not allowed', TG_OP
        USING ERRCODE = 'insufficient_privilege';
END;
$$;

CREATE TRIGGER audit_logs_no_update_delete
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_logs_append_only();

CREATE TRIGGER audit_logs_no_truncate
    BEFORE TRUNCATE ON audit_logs
    FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_append_only();
