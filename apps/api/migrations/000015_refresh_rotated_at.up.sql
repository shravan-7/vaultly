-- Mark which revocations were rotations (ADR-037). A token revoked by
-- rotation less than the reuse grace window ago is a concurrent refresh, not
-- a replay; every other revocation (sign-out, sign-out-everywhere, password
-- reset, theft response) leaves rotated_at NULL and has no grace.
ALTER TABLE refresh_tokens ADD COLUMN rotated_at TIMESTAMPTZ;
