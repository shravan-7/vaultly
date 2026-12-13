-- Expiry warnings (Slice 5.3). The expiry job warns people once that a secret
-- expires within 7 days. expiry_warned_at is the claim: set when the job
-- warns (or when an expiry is set less than 7 days away, since whoever set it
-- knows), cleared whenever the expiry date changes, so a new date gets its
-- own warning (the pattern of vault_memberships.warned_at, ADR-046).
ALTER TABLE secrets ADD COLUMN expiry_warned_at TIMESTAMPTZ;

-- Secrets already inside the window when this ships were set by someone who
-- knew: no flood of emails on deploy.
UPDATE secrets
SET expiry_warned_at = now()
WHERE expires_at IS NOT NULL
  AND expires_at < now() + interval '7 days';

-- The job's scan: live secrets that expire, soonest first, not yet warned.
CREATE INDEX secrets_expiry_warning_idx
    ON secrets (expires_at)
    WHERE status = 'active' AND deleted_at IS NULL
      AND expires_at IS NOT NULL AND expiry_warned_at IS NULL;
