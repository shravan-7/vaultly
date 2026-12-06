-- Tighten the audit log's append-only guard (ADR-035, post-merge review).
--
-- * The actor_id -> NULL exception now applies only when the update comes
--   from the users FK's ON DELETE SET NULL (a referential action runs as a
--   nested trigger, so pg_trigger_depth() > 1). A plain UPDATE of that shape
--   is refused like any other.
-- * The purge door (vaultly.audit_purge = 'on') opens only for a role with
--   the privileges of the table's owner. That role can already disable the
--   triggers, so the door gives it nothing new; any other role that holds
--   DELETE can no longer purge just by setting the flag.
CREATE OR REPLACE FUNCTION audit_logs_append_only() RETURNS trigger
LANGUAGE plpgsql AS $$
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
       AND pg_has_role(current_user, (SELECT relowner FROM pg_class WHERE oid = TG_RELID), 'USAGE') THEN
        RETURN CASE WHEN TG_LEVEL = 'ROW' THEN OLD ELSE NULL END;
    END IF;
    RAISE EXCEPTION 'audit_logs is append-only: % is not allowed', TG_OP
        USING ERRCODE = 'insufficient_privilege';
END;
$$;
