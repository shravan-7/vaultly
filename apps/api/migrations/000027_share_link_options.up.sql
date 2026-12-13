-- Share link options (Slice 5.2, ADR-055). Custom expiry lets a link live up
-- to 30 days, so the Redis windows that bound password guessing (100 a day)
-- would allow ~3,000 guesses. This column is the lifetime cap's count: wrong
-- passwords the link has ever had, incremented atomically with each one.
ALTER TABLE share_links
    ADD COLUMN failed_unlocks INT NOT NULL DEFAULT 0,
    ADD CONSTRAINT share_links_failed_unlocks_chk CHECK (failed_unlocks >= 0);
