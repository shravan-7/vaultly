-- Master key rotation (Slice 6.4, ADR-058). Versions stay immutable
-- (ADR-039), with one door: re-encrypting a version under another master
-- key. The door opens only when all of these hold:
--   - fields_enc is the only column that changes (its key id is part of it);
--   - the session has set vaultly.reencrypt = 'on' for the transaction;
--   - both the login role (session_user) and the current role have the table
--     owner's privileges, so the least-privilege app role can't open it,
--     even through a cascade or a SECURITY DEFINER function (as for the
--     audit log's purge door, 000016).
-- The owner runs the rotation command (`migrate rotate-keys`), which
-- decrypts each value and seals the same bytes again, bound to the same
-- secret and version (ADR-038).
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
