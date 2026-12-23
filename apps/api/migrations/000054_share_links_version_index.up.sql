-- For the trash purge: deleting a secret deletes its versions, and each of
-- those looks for the share links of that version. With 000055, purging 50 of
-- 100,000 secrets takes 14 ms instead of 1.9 s. CONCURRENTLY, and so in a
-- migration of its own, as in 000048.
CREATE INDEX CONCURRENTLY IF NOT EXISTS share_links_secret_version_id_idx ON share_links (secret_version_id);
