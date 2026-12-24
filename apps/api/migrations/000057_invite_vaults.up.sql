-- An invite can name the vaults the person gets when they join (ADR-087).
ALTER TABLE workspace_invites
    -- How long that access lasts, from joining. NULL: until it's revoked.
    ADD COLUMN access_days INTEGER,
    ADD CONSTRAINT workspace_invites_access_days_chk CHECK (access_days BETWEEN 1 AND 365);

CREATE TABLE workspace_invite_vaults (
    invite_id UUID NOT NULL REFERENCES workspace_invites (id) ON DELETE CASCADE,
    vault_id  UUID NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    PRIMARY KEY (invite_id, vault_id)
);

-- For the cascade when a vault is purged.
CREATE INDEX workspace_invite_vaults_vault_idx ON workspace_invite_vaults (vault_id);

-- When the oldest of a version's secret values was first used in its secret:
-- whoever last had the secret before then knows none of them. A version
-- from before this column has none, and counts from the secret's creation.
ALTER TABLE secret_versions ADD COLUMN values_since TIMESTAMPTZ;
ALTER TABLE secret_versions ALTER COLUMN values_since SET DEFAULT now();

-- 000033's trigger, which keeps the new column fixed too.
CREATE OR REPLACE FUNCTION secret_versions_immutable() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF TG_OP = 'UPDATE' THEN
        IF ROW(NEW.id, NEW.secret_id, NEW.workspace_id, NEW.version_number, NEW.fields_enc,
               NEW.created_by, NEW.created_at, NEW.restored_from_version_id, NEW.values_since)
           IS NOT DISTINCT FROM
           ROW(OLD.id, OLD.secret_id, OLD.workspace_id, OLD.version_number, OLD.fields_enc,
               OLD.created_by, OLD.created_at, OLD.restored_from_version_id, OLD.values_since) THEN
            RETURN NEW;
        END IF;
        IF coalesce(current_setting('vaultly.reencrypt', true), '') = 'on'
           AND pg_has_role(current_user, (SELECT relowner FROM pg_class WHERE oid = TG_RELID), 'USAGE')
           AND pg_has_role(session_user, (SELECT relowner FROM pg_class WHERE oid = TG_RELID), 'USAGE')
           AND ROW(NEW.id, NEW.secret_id, NEW.workspace_id, NEW.version_number, NEW.version_label,
                   NEW.created_by, NEW.created_at, NEW.restored_from_version_id, NEW.values_since)
               IS NOT DISTINCT FROM
               ROW(OLD.id, OLD.secret_id, OLD.workspace_id, OLD.version_number, OLD.version_label,
                   OLD.created_by, OLD.created_at, OLD.restored_from_version_id, OLD.values_since) THEN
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

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultly_app') THEN
        GRANT SELECT, INSERT ON workspace_invite_vaults TO vaultly_app;
    END IF;
END $$;
