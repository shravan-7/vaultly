-- Access requests (Slice 3.2, ADR-045): a member or viewer asks for a vault
-- they can't open; an owner or admin approves (creating a grant) or rejects.
-- The request is the record of who asked and who decided; the grant
-- (vault_memberships, ADR-044) is what decides access.

-- The status enum dates from 000002; requests can now also be withdrawn by
-- their requester. (Added before any use in this file, as Postgres requires.)
ALTER TYPE access_request_status ADD VALUE IF NOT EXISTS 'withdrawn' AFTER 'rejected';

CREATE TABLE access_requests (
    id                UUID                   PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id      UUID                   NOT NULL REFERENCES workspaces (id),
    vault_id          UUID                   NOT NULL REFERENCES vaults (id),
    requester_id      UUID                   NOT NULL REFERENCES users (id),
    message           TEXT                   NOT NULL DEFAULT '',
    status            access_request_status  NOT NULL DEFAULT 'pending',
    reviewed_by       UUID                   REFERENCES users (id),
    reviewed_at       TIMESTAMPTZ,
    grant_expires_at  TIMESTAMPTZ,           -- the approved grant's expiry; NULL: permanent (or not approved)
    rejection_reason  TEXT                   NOT NULL DEFAULT '',
    created_at        TIMESTAMPTZ            NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ            NOT NULL DEFAULT now(),

    CONSTRAINT access_requests_message_length_chk CHECK (char_length(message) <= 500),
    CONSTRAINT access_requests_reason_length_chk CHECK (char_length(rejection_reason) <= 500),
    -- A decision names who made it and when; a pending or withdrawn request
    -- names no reviewer.
    CONSTRAINT access_requests_review_chk CHECK (
        (status IN ('approved', 'rejected', 'expired')) = (reviewed_by IS NOT NULL AND reviewed_at IS NOT NULL)
    )
);

-- At most one pending request per person per vault.
CREATE UNIQUE INDEX access_requests_one_pending_idx
    ON access_requests (vault_id, requester_id)
    WHERE status = 'pending';

-- The admin queue, and "my requests".
CREATE INDEX access_requests_workspace_idx ON access_requests (workspace_id, status, created_at DESC);
CREATE INDEX access_requests_requester_idx ON access_requests (requester_id, created_at DESC);

-- A grant made by approving a request points back at it, so the expiry job
-- (3.3) can mark the request expired and the review (3.4) can show it.
ALTER TABLE vault_memberships
    ADD COLUMN access_request_id UUID REFERENCES access_requests (id);
