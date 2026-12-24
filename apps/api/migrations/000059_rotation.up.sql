-- How often a secret's values should change, and when they last did (ADR-089).
ALTER TABLE secrets
    ADD COLUMN rotate_every_days INTEGER,
    -- When a value in it was last one it never had before. Restoring an old
    -- version, or editing a label or comment, doesn't count.
    ADD COLUMN rotated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- The reminder's claim: cleared when the values or the interval change.
    ADD COLUMN rotation_warned_at TIMESTAMPTZ,
    ADD CONSTRAINT secrets_rotate_every_days_chk CHECK (rotate_every_days BETWEEN 1 AND 3650);

-- The best there is on record: the last version that wasn't a restored one.
UPDATE secrets s
SET rotated_at = COALESCE((
    SELECT max(v.created_at) FROM secret_versions v
    WHERE v.secret_id = s.id AND v.restored_from_version_id IS NULL), s.created_at);

CREATE INDEX secrets_rotation_idx ON secrets (rotated_at)
    WHERE rotate_every_days IS NOT NULL AND rotation_warned_at IS NULL AND deleted_at IS NULL;

ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_chk,
    ADD CONSTRAINT notifications_kind_chk CHECK (kind IN (
        'access_requested', 'access_decided', 'access_expiring', 'secret_expiring', 'secret_rotation_due',
        'workspace_invited', 'role_changed', 'two_factor_reset', 'webhook_disabled'
    ));
