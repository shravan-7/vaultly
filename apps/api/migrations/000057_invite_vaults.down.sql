-- 000033's trigger again.
CREATE OR REPLACE FUNCTION secret_versions_immutable() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF ROW(NEW.id, NEW.secret_id, NEW.workspace_id, NEW.version_number, NEW.fields_enc,
               NEW.created_by, NEW.created_at, NEW.restored_from_version_id)
           IS NOT DISTINCT FROM
           ROW(OLD.id, OLD.secret_id, OLD.workspace_id, OLD.version_number, OLD.fields_enc,
               OLD.created_by, OLD.created_at, OLD.restored_from_version_id) THEN
            RETURN NEW;
        END IF;
        IF coalesce(current_setting('vaultly.reencrypt', true), '') = 'on'
           AND pg_has_role(current_user, (SELECT relowner FROM pg_class WHERE oid = TG_RELID), 'USAGE')
           AND pg_has_role(session_user, (SELECT relowner FROM pg_class WHERE oid = TG_RELID), 'USAGE')
           AND ROW(NEW.id, NEW.secret_id, NEW.workspace_id, NEW.version_number, NEW.version_label,
                   NEW.created_by, NEW.created_at, NEW.restored_from_version_id)
               IS NOT DISTINCT FROM
               ROW(OLD.id, OLD.secret_id, OLD.workspace_id, OLD.version_number, OLD.version_label,
                   OLD.created_by, OLD.created_at, OLD.restored_from_version_id) THEN
            RETURN NEW;
        END IF;
        RAISE EXCEPTION 'secret_versions are immutable: only version_label can change'
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF NOT EXISTS (SELECT 1 FROM secrets WHERE id = OLD.secret_id) THEN
        RETURN OLD; -- the secret is gone: cascading from its deletion
    END IF;
    RAISE EXCEPTION 'secret_versions are immutable: a version is deleted only with its secret'
        USING ERRCODE = 'insufficient_privilege';
END;
$$;
ALTER TABLE secret_versions DROP COLUMN values_since;

DROP TABLE workspace_invite_vaults;
ALTER TABLE workspace_invites
    DROP CONSTRAINT workspace_invites_access_days_chk,
    DROP COLUMN access_days;
