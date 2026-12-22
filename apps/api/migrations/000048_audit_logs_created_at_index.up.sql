-- For the audit retention's purge (Slice 10.4, ADR-076); the other indexes
-- start with the workspace. In a migration of its own, as CONCURRENTLY can't
-- run in a transaction: every audited request writes to this table, and a
-- plain build would hold them all up on a large one.
CREATE INDEX CONCURRENTLY IF NOT EXISTS audit_logs_created_at_idx ON audit_logs (created_at);
