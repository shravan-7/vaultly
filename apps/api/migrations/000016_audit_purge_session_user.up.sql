-- Close the purge door to referential cascades (post-merge security review).
--
-- A FK's ON DELETE CASCADE runs as the referencing table's owner, so inside
-- the trigger current_user is the owner even when the session that deleted
-- the parent row is the least-privilege app role. With only a current_user
-- check, the app could SET vaultly.audit_purge = 'on' and DELETE a workspace
-- to wipe its audit history through the cascade. The door now also requires
-- the login role (session_user) to have the owner's privileges.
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
       AND pg_has_role(current_user, (SELECT relowner FROM pg_class WHERE oid = TG_RELID), 'USAGE')
       AND pg_has_role(session_user, (SELECT relowner FROM pg_class WHERE oid = TG_RELID), 'USAGE') THEN
        RETURN CASE WHEN TG_LEVEL = 'ROW' THEN OLD ELSE NULL END;
    END IF;
    RAISE EXCEPTION 'audit_logs is append-only: % is not allowed', TG_OP
        USING ERRCODE = 'insufficient_privilege';
END;
$$;
