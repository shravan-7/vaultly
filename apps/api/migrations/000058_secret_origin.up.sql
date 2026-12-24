-- The secret a copy was first made from (ADR-088). A copy starts with the same
-- value, so whoever knew the one knows the other. Not a foreign key: it still
-- ties copies together once the first one is deleted for good.
ALTER TABLE secrets ADD COLUMN origin_id UUID;
