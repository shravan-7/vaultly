-- Version history can't be rolled back or rewritten behind the app's back
-- (ADR-039). Encryption binds each blob to its version (ADR-038), but someone
-- with database write access could still point a secret at an older,
-- genuine version, or renumber versions. The database now refuses both, for
-- every role that doesn't own the tables (the app connects as vaultly_app).

-- 1. Versions are immutable. Only version_label may change (it's a
--    user-editable name). A version is deleted only once its secret is
--    gone (the FK cascade): checked against the secret row itself, not the
--    trigger depth, which a role can raise with triggers on its own temp
--    tables.
CREATE FUNCTION secret_versions_immutable() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF ROW(NEW.id, NEW.secret_id, NEW.workspace_id, NEW.version_number, NEW.fields_enc,
               NEW.created_by, NEW.created_at)
           IS NOT DISTINCT FROM
           ROW(OLD.id, OLD.secret_id, OLD.workspace_id, OLD.version_number, OLD.fields_enc,
               OLD.created_by, OLD.created_at) THEN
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

CREATE TRIGGER secret_versions_immutable
    BEFORE UPDATE OR DELETE ON secret_versions
    FOR EACH ROW EXECUTE FUNCTION secret_versions_immutable();

-- 2. A secret's current version is always its newest. Restoring an old
--    version appends a copy (ADR-033), so the app never needs anything else.
--    Checked at commit (deferred), when the secret and its newest version
--    are both in place, whichever was written first.
CREATE FUNCTION secrets_current_is_latest() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    sid    UUID;
    latest UUID;
    cur    UUID;
BEGIN
    -- Separate branches: NEW has no secret_id on secrets, no id meaning the
    -- secret on secret_versions.
    IF TG_TABLE_NAME = 'secrets' THEN
        sid := NEW.id;
    ELSE
        sid := NEW.secret_id;
    END IF;
    SELECT current_version_id INTO cur FROM secrets WHERE id = sid;
    IF NOT FOUND THEN
        RETURN NULL; -- the secret is gone (a cascade); nothing to check
    END IF;
    SELECT id INTO latest FROM secret_versions
    WHERE secret_id = sid ORDER BY version_number DESC LIMIT 1;
    IF cur IS DISTINCT FROM latest THEN
        RAISE EXCEPTION 'secret %: the current version must be its newest version', sid
            USING ERRCODE = 'integrity_constraint_violation';
    END IF;
    RETURN NULL;
END;
$$;

CREATE CONSTRAINT TRIGGER secrets_current_is_latest
    AFTER INSERT OR UPDATE OF current_version_id ON secrets
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION secrets_current_is_latest();

CREATE CONSTRAINT TRIGGER secret_versions_current_is_latest
    AFTER INSERT ON secret_versions
    DEFERRABLE INITIALLY DEFERRED
    FOR EACH ROW EXECUTE FUNCTION secrets_current_is_latest();
