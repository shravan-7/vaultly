-- What happened to one vault and in it, newest first (ListAuditLogs). Without
-- it, a vault little happened in took a scan of the whole log. The expression
-- must stay the query's. In a migration of its own, as CONCURRENTLY can't run
-- in a transaction.
CREATE INDEX CONCURRENTLY IF NOT EXISTS audit_logs_about_vault_idx
    ON audit_logs (workspace_id, (CASE WHEN resource_type = 'vault' THEN resource_id::text ELSE metadata->>'vaultId' END), created_at DESC, id DESC)
    WHERE CASE WHEN resource_type = 'vault' THEN resource_id::text ELSE metadata->>'vaultId' END IS NOT NULL;
