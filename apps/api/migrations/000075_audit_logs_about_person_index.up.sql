-- What happened to one person: their membership, and what was given to them or
-- taken away. As 000074, for the subject.
CREATE INDEX CONCURRENTLY IF NOT EXISTS audit_logs_about_person_idx
    ON audit_logs (workspace_id, (CASE WHEN resource_type = 'member' THEN resource_id::text ELSE metadata->>'userId' END), created_at DESC, id DESC)
    WHERE CASE WHEN resource_type = 'member' THEN resource_id::text ELSE metadata->>'userId' END IS NOT NULL;
