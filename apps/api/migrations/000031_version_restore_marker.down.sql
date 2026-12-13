CREATE OR REPLACE FUNCTION secret_versions_immutable() RETURNS trigger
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

ALTER TABLE secret_versions DROP CONSTRAINT IF EXISTS secret_versions_restored_from_fk;
ALTER TABLE secret_versions DROP COLUMN IF EXISTS restored_from_version_id;
ALTER TABLE secret_versions DROP CONSTRAINT IF EXISTS secret_versions_secret_id_id_key;
