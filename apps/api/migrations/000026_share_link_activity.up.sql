-- Share link activity (Slice 5.1): what happened to a link, for the person
-- who shared it. view_count stays the one counter and the audit log's
-- share_link.viewed the permanent record; this is the history the creator
-- sees, written in the same transaction as both.
CREATE TABLE share_link_views (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    share_link_id UUID        NOT NULL REFERENCES share_links (id) ON DELETE CASCADE,
    viewed_at     TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    ip_address    INET,
    user_agent    TEXT
);

-- Newest first, id as the tie-breaker (keyset paging).
CREATE INDEX share_link_views_link_time_idx ON share_link_views (share_link_id, viewed_at DESC, id DESC);

ALTER TABLE share_links
    ADD COLUMN last_viewed_at    TIMESTAMPTZ,
    ADD COLUMN notify_on_view    BOOLEAN     NOT NULL DEFAULT false,
    ADD COLUMN last_notified_at  TIMESTAMPTZ;

-- Links viewed before this slice: the audit log has when.
UPDATE share_links l
SET last_viewed_at = a.last_viewed
FROM (
    SELECT resource_id, max(created_at) AS last_viewed
    FROM audit_logs
    WHERE resource_type = 'share_link' AND action = 'share_link.viewed'
    GROUP BY resource_id
) a
WHERE a.resource_id = l.id;
