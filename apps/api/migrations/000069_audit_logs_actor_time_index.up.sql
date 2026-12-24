-- When someone last did something, and what one person did, newest first. It
-- takes the place of audit_logs_actor_id_idx, which had no time in it (dropped
-- in 000070). In a migration of its own, as CONCURRENTLY can't run in a
-- transaction.
CREATE INDEX CONCURRENTLY IF NOT EXISTS audit_logs_actor_time_idx
    ON audit_logs (workspace_id, actor_id, created_at DESC);
