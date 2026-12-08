-- A session is one sign-in: its refresh tokens rotate, but they all share a
-- family_id (Slice 4.4, ADR-051). Re-verification is marked against the
-- family, so it lasts across rotations and belongs to this session only.
-- Existing tokens each start their own family.
ALTER TABLE refresh_tokens ADD COLUMN family_id UUID NOT NULL DEFAULT gen_random_uuid();
