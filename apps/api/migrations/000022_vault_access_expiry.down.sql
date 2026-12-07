DROP INDEX IF EXISTS vault_memberships_expiry_idx;
ALTER TABLE vault_memberships DROP COLUMN IF EXISTS warned_at;
