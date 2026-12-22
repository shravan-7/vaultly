-- Chat formats for webhooks (Slice 10.3, ADR-075): how a delivery's body is
-- written. Set when the webhook is made.
ALTER TABLE webhooks
    ADD COLUMN format TEXT NOT NULL DEFAULT 'json',
    ADD CONSTRAINT webhooks_format_chk CHECK (format IN ('json', 'slack', 'discord', 'teams'));
