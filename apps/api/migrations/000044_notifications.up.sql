-- Notification center (Slice 10.1, ADR-073).
--
-- One row per person per event they should hear about. data holds what the
-- app shows (names, dates, ids to link to), never a secret's value or label.
-- Who did it is actor_id, read from their account: once that's deleted, no
-- name or address of theirs is left behind here (ADR-062).
CREATE TABLE notifications (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    workspace_id UUID        REFERENCES workspaces (id) ON DELETE CASCADE,  -- NULL: about the account
    kind         TEXT        NOT NULL,
    actor_id     UUID        REFERENCES users (id) ON DELETE SET NULL,
    subject_id   UUID,       -- the request, invite, vault or secret it's about
    data         JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at      TIMESTAMPTZ,

    CONSTRAINT notifications_kind_chk CHECK (kind IN (
        'access_requested', 'access_decided', 'access_expiring', 'secret_expiring',
        'workspace_invited', 'role_changed', 'two_factor_reset'
    )),
    CONSTRAINT notifications_data_chk CHECK (jsonb_typeof(data) = 'object')
);

-- The bell: a person's newest, and their unread count.
CREATE INDEX notifications_user_idx ON notifications (user_id, created_at DESC, id DESC);
CREATE INDEX notifications_unread_idx ON notifications (user_id) WHERE read_at IS NULL;
-- Settling what's been dealt with (a request decided, an invite accepted).
CREATE INDEX notifications_subject_idx ON notifications (subject_id) WHERE read_at IS NULL;
-- Settling what a workspace can no longer act on.
CREATE INDEX notifications_workspace_idx ON notifications (workspace_id) WHERE read_at IS NULL;
-- The worker's purge.
CREATE INDEX notifications_created_idx ON notifications (created_at);

-- Which kinds a person also wants by email. No row: yes.
CREATE TABLE notification_preferences (
    user_id    UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       TEXT        NOT NULL,
    email      BOOLEAN     NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, kind)
);

-- Notifications aren't history (the audit log is): the worker purges old
-- ones, and leaving a workspace or deleting an account removes them.
-- Granted here when the app role already exists (an upgrade that doesn't
-- re-run app-role.sql), and by app-role.sql otherwise.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultly_app') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON notifications, notification_preferences TO vaultly_app;
    END IF;
END $$;
