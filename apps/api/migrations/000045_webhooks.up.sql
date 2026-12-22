-- Webhooks (Slice 10.2, ADR-074).
--
-- config_enc is the URL and the signing secret, sealed with the master key
-- (a chat webhook's URL is a credential in itself); host is what's shown.
-- Deleting is soft: a delivery being queued by another transaction must
-- never fail that transaction's foreign key. The worker purges later.
CREATE TABLE webhooks (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id    UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    name            TEXT        NOT NULL,
    host            TEXT        NOT NULL,
    config_enc      TEXT        NOT NULL,
    events          TEXT[]      NOT NULL,       -- audit actions
    enabled         BOOLEAN     NOT NULL DEFAULT true,
    disabled_reason TEXT,                       -- NULL when a person turned it off
    failing_since   TIMESTAMPTZ,                -- first failure since the last success
    url_version     INT         NOT NULL DEFAULT 1,  -- goes up when the URL changes
    created_by      UUID        REFERENCES users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ,

    CONSTRAINT webhooks_name_chk CHECK (char_length(name) BETWEEN 1 AND 100),
    CONSTRAINT webhooks_events_chk CHECK (cardinality(events) > 0),
    CONSTRAINT webhooks_disabled_reason_chk CHECK (disabled_reason IN ('failing', 'gone')),
    CONSTRAINT webhooks_deleted_off_chk CHECK (deleted_at IS NULL OR NOT enabled)
);

CREATE INDEX webhooks_workspace_idx ON webhooks (workspace_id) WHERE deleted_at IS NULL;

-- One row per event per webhook, kept 30 days. The payload is built from
-- the audit entry when it's sent, so nothing is copied here.
CREATE TABLE webhook_deliveries (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    webhook_id      UUID        NOT NULL REFERENCES webhooks (id) ON DELETE CASCADE,
    audit_log_id    UUID        REFERENCES audit_logs (id) ON DELETE CASCADE,  -- NULL: a test
    event           TEXT        NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending',
    attempts        INT         NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    claimed_until   TIMESTAMPTZ,  -- a worker is sending it, until then at most
    last_attempt_at TIMESTAMPTZ,
    response_status INT,
    response_body   TEXT,       -- its first 1,024 bytes
    error           TEXT,       -- why there was no response
    duration_ms     INT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),

    CONSTRAINT webhook_deliveries_status_chk CHECK (status IN ('pending', 'delivered', 'failed'))
);

CREATE INDEX webhook_deliveries_due_idx ON webhook_deliveries (webhook_id, next_attempt_at) WHERE status = 'pending';
CREATE INDEX webhook_deliveries_claimed_idx ON webhook_deliveries (webhook_id) WHERE claimed_until IS NOT NULL;
CREATE INDEX webhook_deliveries_recent_idx ON webhook_deliveries (webhook_id, created_at DESC, id DESC);
CREATE INDEX webhook_deliveries_audit_idx ON webhook_deliveries (audit_log_id);
CREATE INDEX webhook_deliveries_created_idx ON webhook_deliveries (created_at);

-- Every audit entry queues its deliveries in its own transaction, whoever
-- writes it: the API, the worker, or a function like purge_trashed_secrets.
-- The last event of a deleted workspace is its deletion.
CREATE FUNCTION queue_webhook_deliveries() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO public.webhook_deliveries (webhook_id, audit_log_id, event)
    SELECT w.id, NEW.id, NEW.action
    FROM public.webhooks w
    JOIN public.workspaces ws ON ws.id = w.workspace_id
    WHERE w.workspace_id = NEW.workspace_id
      AND w.deleted_at IS NULL
      AND w.enabled
      AND NEW.action = ANY (w.events)
      AND (ws.deleted_at IS NULL OR NEW.action = 'workspace.deleted');
    RETURN NULL;
END;
$$;

CREATE TRIGGER audit_logs_queue_webhooks
    AFTER INSERT ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION queue_webhook_deliveries();

-- Owners and admins are told when a webhook is turned off.
ALTER TABLE notifications
    DROP CONSTRAINT notifications_kind_chk,
    ADD CONSTRAINT notifications_kind_chk CHECK (kind IN (
        'access_requested', 'access_decided', 'access_expiring', 'secret_expiring',
        'workspace_invited', 'role_changed', 'two_factor_reset', 'webhook_disabled'
    ));

-- The worker purges both (their history is in the audit log).
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultly_app') THEN
        GRANT SELECT, INSERT, UPDATE, DELETE ON webhooks, webhook_deliveries TO vaultly_app;
    END IF;
END $$;
