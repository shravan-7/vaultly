-- What someone opened last (ADR-091), without reading all they ever did. In a
-- migration of its own, as CONCURRENTLY can't run in a transaction.
CREATE INDEX CONCURRENTLY IF NOT EXISTS audit_logs_opened_idx
    ON audit_logs (workspace_id, actor_id, created_at DESC)
    WHERE action = 'secret.viewed';
