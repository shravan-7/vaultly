-- Where a workspace may be used from (Slice 12.3, ADR-083), for people and
-- for service accounts. Empty: anywhere.
ALTER TABLE workspaces
    ADD COLUMN people_ip_ranges          CIDR[] NOT NULL DEFAULT '{}',
    ADD COLUMN service_account_ip_ranges CIDR[] NOT NULL DEFAULT '{}';
