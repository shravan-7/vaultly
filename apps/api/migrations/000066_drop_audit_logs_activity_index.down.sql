CREATE INDEX CONCURRENTLY IF NOT EXISTS audit_logs_activity_idx
    ON audit_logs (workspace_id, created_at) INCLUDE (action, resource_id, actor_id)
    WHERE action IN ('secret.viewed', 'secret.version_viewed', 'secret.created',
                     'secret.updated', 'secret.version_restored', 'share_link.created');
