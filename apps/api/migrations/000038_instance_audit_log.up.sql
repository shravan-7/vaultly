-- The instance audit log (Slice 7.4, ADR-064): what the operator, and
-- later instance admins (Slice 9.3), do to accounts. It belongs to no
-- workspace, unlike audit_logs (ADR-035).
--
-- Append-only for everyone, the owner included: no update, delete or
-- truncate. The app role may only read it (app-role.sql); the operator's
-- commands, run as the owner, write it.
CREATE TABLE instance_audit_logs (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_label   TEXT        NOT NULL,                -- who did it, e.g. "operator (migrate reset-2fa)"
    actor_id      UUID,                                -- an instance admin's user id, when there is one (9.3)
    action        TEXT        NOT NULL,                -- e.g. "user.two_factor_reset"
    target_user_id UUID,
    target_email  TEXT,                                -- snapshot
    metadata      JSONB       NOT NULL DEFAULT '{}',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);

CREATE INDEX instance_audit_logs_time_idx ON instance_audit_logs (created_at DESC, id DESC);

CREATE FUNCTION instance_audit_logs_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'instance_audit_logs is append-only: % is not allowed', TG_OP
        USING ERRCODE = 'insufficient_privilege';
END;
$$;

CREATE TRIGGER instance_audit_logs_no_change
    BEFORE UPDATE OR DELETE ON instance_audit_logs
    FOR EACH ROW EXECUTE FUNCTION instance_audit_logs_append_only();

CREATE TRIGGER instance_audit_logs_no_truncate
    BEFORE TRUNCATE ON instance_audit_logs
    FOR EACH STATEMENT EXECUTE FUNCTION instance_audit_logs_append_only();

-- On an instance where app-role.sql already ran, its default privileges
-- just granted the app INSERT and UPDATE on this table. Take them back here,
-- so an upgrade that doesn't re-run the script is safe too.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultly_app') THEN
        REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON instance_audit_logs FROM vaultly_app;
    END IF;
END $$;
