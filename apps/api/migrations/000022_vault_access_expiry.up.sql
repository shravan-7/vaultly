-- Grant expiry (Slice 3.3, ADR-046). Access already ends at expires_at (the
-- can_open_vault() check, 000020); the vault_access:expire job revokes the
-- grant afterwards, ends what it left behind, and emails the person.

-- When the "your access ends soon" email was claimed for this grant: at most
-- one per grant. Changing the expiry clears it, so the new end is warned of.
ALTER TABLE vault_memberships ADD COLUMN warned_at TIMESTAMPTZ;

-- The job's scan: unrevoked grants that end, soonest first.
CREATE INDEX vault_memberships_expiry_idx
    ON vault_memberships (expires_at)
    WHERE revoked_at IS NULL AND expires_at IS NOT NULL;
