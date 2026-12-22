DROP TRIGGER IF EXISTS audit_logs_queue_webhooks ON audit_logs;
DROP FUNCTION IF EXISTS queue_webhook_deliveries();
DROP TABLE IF EXISTS webhook_deliveries;
DROP TABLE IF EXISTS webhooks;
DELETE FROM notifications WHERE kind = 'webhook_disabled';
DELETE FROM notification_preferences WHERE kind = 'webhook_disabled';
ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_chk,
    ADD CONSTRAINT notifications_kind_chk CHECK (kind IN (
        'access_requested', 'access_decided', 'access_expiring', 'secret_expiring',
        'workspace_invited', 'role_changed', 'two_factor_reset'
    ));
