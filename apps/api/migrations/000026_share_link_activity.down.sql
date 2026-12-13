ALTER TABLE share_links
    DROP COLUMN IF EXISTS last_notified_at,
    DROP COLUMN IF EXISTS notify_on_view,
    DROP COLUMN IF EXISTS last_viewed_at;
DROP TABLE IF EXISTS share_link_views;
