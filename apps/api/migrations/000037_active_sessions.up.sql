-- Active sessions (Slice 7.3, ADR-063).
--
-- A session is a refresh-token family (ADR-051). Each refresh writes a new
-- row, so the family's live row already says when it was last used
-- (created_at), from where (ip_address) and with what (user_agent). What it
-- lacks: when the session began, which rotation forgets, and whether its
-- owner signed it out (which, unlike rotation, must end its access tokens
-- at once).
ALTER TABLE refresh_tokens ADD COLUMN session_started_at TIMESTAMPTZ;
UPDATE refresh_tokens r
SET session_started_at = f.started
FROM (SELECT family_id, min(created_at) AS started FROM refresh_tokens GROUP BY family_id) f
WHERE r.family_id = f.family_id;
ALTER TABLE refresh_tokens
    ALTER COLUMN session_started_at SET DEFAULT now(),
    ALTER COLUMN session_started_at SET NOT NULL,
    ADD COLUMN signed_out_at TIMESTAMPTZ;      -- set on every row of a family its owner signed out

CREATE INDEX refresh_tokens_family_idx ON refresh_tokens (user_id, family_id);

-- The browsers an account has signed in from, by a long-lived random cookie
-- (vaultly_device), stored as its SHA-256. A sign-in from one the account
-- hasn't used before emails the owner.
CREATE TABLE user_devices (
    user_id       UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    device_hash   TEXT        NOT NULL,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, device_hash)
);

-- The owner can turn the new-browser email off.
ALTER TABLE users ADD COLUMN notify_new_sign_in BOOLEAN NOT NULL DEFAULT TRUE;
