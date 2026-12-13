ALTER TABLE share_links
    DROP CONSTRAINT IF EXISTS share_links_failed_unlocks_chk,
    DROP COLUMN IF EXISTS failed_unlocks;
