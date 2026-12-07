ALTER TABLE vault_memberships DROP COLUMN IF EXISTS access_request_id;
DROP TABLE IF EXISTS access_requests;
-- Postgres can't drop an enum value; 'withdrawn' stays on access_request_status.
