DELETE FROM notifications WHERE kind = 'secret_received';
DELETE FROM notification_preferences WHERE kind = 'secret_received';
ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_chk,
    ADD CONSTRAINT notifications_kind_chk CHECK (kind IN (
        'access_requested', 'access_decided', 'access_expiring', 'secret_expiring', 'secret_rotation_due',
        'workspace_invited', 'role_changed', 'two_factor_reset', 'webhook_disabled'
    ));
DROP TABLE secret_requests;
