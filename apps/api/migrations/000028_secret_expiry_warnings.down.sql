DROP INDEX IF EXISTS secrets_expiry_warning_idx;
ALTER TABLE secrets DROP COLUMN IF EXISTS expiry_warned_at;
