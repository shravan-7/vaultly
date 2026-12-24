-- audit_logs_activity_idx (000064) left out two ways a value is shown: copying
-- a secret, and comparing versions with their values. This one has them; the
-- dashboard's queries repeat its condition word for word to be answered from it.
-- In a migration of its own, as CONCURRENTLY can't run in a transaction.
CREATE INDEX CONCURRENTLY IF NOT EXISTS audit_logs_use_idx
    ON audit_logs (workspace_id, created_at) INCLUDE (action, resource_id, actor_id)
    WHERE action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied', 'secret.created',
                     'secret.updated', 'secret.version_restored', 'share_link.created')
       OR (action = 'secret.versions_compared' AND metadata->>'revealed' = 'true');
