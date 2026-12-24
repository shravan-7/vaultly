DELETE FROM notifications WHERE kind = 'secret_rotation_due';
DELETE FROM notification_preferences WHERE kind = 'secret_rotation_due';
ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_chk,
    ADD CONSTRAINT notifications_kind_chk CHECK (kind IN (
        'access_requested', 'access_decided', 'access_expiring', 'secret_expiring',
        'workspace_invited', 'role_changed', 'two_factor_reset', 'webhook_disabled'
    ));

DROP INDEX secrets_rotation_idx;
ALTER TABLE secrets
    DROP CONSTRAINT secrets_rotate_every_days_chk,
    DROP COLUMN rotation_warned_at,
    DROP COLUMN rotated_at,
    DROP COLUMN rotate_every_days;
