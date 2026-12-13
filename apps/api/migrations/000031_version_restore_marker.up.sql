-- Restore markers (Slice 5.6). A restore appends a copy of an old version
-- (ADR-033); restored_from_version_id records which one, so the history can
-- say "restored from v3". NULL for every version made by an edit, and for
-- history from before this slice.

-- The FK is composite, so the database itself refuses a restore source from
-- another secret.
ALTER TABLE secret_versions
    ADD CONSTRAINT secret_versions_secret_id_id_key UNIQUE (secret_id, id);

ALTER TABLE secret_versions ADD COLUMN restored_from_version_id UUID;

-- NO ACTION, not SET NULL: when a secret is deleted all its versions go in
-- the same cascade, and the check runs at the end of the statement, when none
-- of them is left referencing another. SET NULL would fire an UPDATE, which
-- the immutability trigger refuses. With a NULL restored_from_version_id the
-- FK is not checked (MATCH SIMPLE).
ALTER TABLE secret_versions
    ADD CONSTRAINT secret_versions_restored_from_fk
    FOREIGN KEY (secret_id, restored_from_version_id)
    REFERENCES secret_versions (secret_id, id) ON DELETE NO ACTION;

-- Versions stay immutable (ADR-039): the new column can't change either, so
-- the trigger's comparison now includes it. Only version_label can.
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
