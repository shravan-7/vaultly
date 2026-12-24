CREATE INDEX CONCURRENTLY IF NOT EXISTS audit_logs_actor_id_idx
    ON audit_logs (workspace_id, actor_id);
