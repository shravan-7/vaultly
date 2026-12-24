-- Least-privilege database role for the API and worker (SECURITY.md §9,
-- ADR-035). Plain SQL, so it runs the same on RDS, Cloud SQL, Azure or a
-- self-hosted Postgres.
--
-- Why: the audit log's append-only triggers can be disabled by the table's
-- owner or a superuser. The guarantee holds against a compromised app only
-- if the app connects as a role that is neither.
--
-- How:
--   1. Run migrations as the role that owns the tables (`make migrate-up`
--      with that role's DATABASE_URL).
--   2. As that same owner role, run this script, then set a password:
--        psql "$OWNER_DATABASE_URL" -f scripts/db/app-role.sql
--        psql "$OWNER_DATABASE_URL" -c '\password vaultly_app'
--   3. Point the API's and worker's DATABASE_URL at vaultly_app, and keep the
--      owner's credentials for migrations only.
--
-- Idempotent: safe to re-run. Tables added by later migrations, run by the
-- same owner, are covered by the default privileges below, so re-running is
-- only needed to repair grants.

DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultly_app') THEN
        CREATE ROLE vaultly_app LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
    END IF;
END $$;

DO $$
BEGIN
    EXECUTE format('GRANT CONNECT ON DATABASE %I TO vaultly_app', current_database());
END $$;

GRANT USAGE ON SCHEMA public TO vaultly_app;

-- Ordinary data: read, insert and update rows, never change the schema.
-- The app deletes nothing it owns a record of: workspaces, vaults, secrets
-- and share links are soft-deleted or revoked, and versions and the audit
-- log are immutable (ADR-035, ADR-039). So DELETE is granted only where the
-- worker purges: expired tokens, and share links that ended over 30 days
-- ago (their history stays in the audit log), and share link views, pruned
-- in the view's transaction (Slice 5.1), and saved filters, which people
-- delete (Slice 5.5), and vault exports (Slice 6.6, below). A new table that needs it
-- must grant it here explicitly.
GRANT SELECT, INSERT, UPDATE ON ALL TABLES IN SCHEMA public TO vaultly_app;
REVOKE DELETE, TRUNCATE ON ALL TABLES IN SCHEMA public FROM vaultly_app;
GRANT DELETE ON refresh_tokens, password_resets, email_verification_tokens, revoked_access_tokens, share_links, share_link_views, saved_filters TO vaultly_app;
-- Two-factor backup codes are replaced as a set (Slice 4.2), and a Google or
-- GitHub sign-in is unlinked (Slices 4.6, 4.7): neither is history.
GRANT DELETE ON user_backup_codes, oauth_accounts TO vaultly_app;
-- Vault exports (Slice 6.6) are files, not history: the worker deletes them
-- (and their rows) after 7 days.
DO $$
BEGIN
    IF to_regclass('public.vault_exports') IS NOT NULL THEN
        GRANT DELETE ON vault_exports TO vaultly_app;
    END IF;
    -- Email-change links (Slice 7.2) are tokens like the others: the
    -- worker purges expired ones.
    IF to_regclass('public.email_change_tokens') IS NOT NULL THEN
        GRANT DELETE ON email_change_tokens TO vaultly_app;
    END IF;
    -- Passkeys (Slice 12.2, ADR-082) are removed by their owner.
    IF to_regclass('public.user_passkeys') IS NOT NULL THEN
        GRANT DELETE ON user_passkeys TO vaultly_app;
    END IF;
    -- A deleted account forgets its browsers (Slices 7.2, 7.3).
    IF to_regclass('public.user_devices') IS NOT NULL THEN
        GRANT DELETE ON user_devices TO vaultly_app;
    END IF;
    -- Notifications (Slice 10.1, ADR-073) aren't history: the worker purges
    -- old ones, and they go when someone leaves or deletes their account.
    IF to_regclass('public.notifications') IS NOT NULL THEN
        GRANT DELETE ON notifications, notification_preferences TO vaultly_app;
    END IF;
    -- Webhooks and their deliveries (Slice 10.2, ADR-074): the worker purges
    -- old deliveries and deleted webhooks; the audit log keeps the history.
    IF to_regclass('public.webhooks') IS NOT NULL THEN
        GRANT DELETE ON webhooks, webhook_deliveries TO vaultly_app;
    END IF;
    -- Who is in a group and what it opens (ADR-090): the audit log keeps
    -- the history, and the grants they gave are revoked, not deleted.
    IF to_regclass('public.group_members') IS NOT NULL THEN
        GRANT DELETE ON group_members, group_vaults TO vaultly_app;
    END IF;
    -- Favorites (ADR-091) are someone's own shortcuts.
    IF to_regclass('public.secret_favorites') IS NOT NULL THEN
        GRANT DELETE ON secret_favorites TO vaultly_app;
    END IF;
    -- Pinned vaults (ADR-096), the same.
    IF to_regclass('public.vault_pins') IS NOT NULL THEN
        GRANT DELETE ON vault_pins TO vaultly_app;
    END IF;
    -- Secret requests (ADR-092) are purged 30 days after they end.
    IF to_regclass('public.secret_requests') IS NOT NULL THEN
        GRANT DELETE ON secret_requests TO vaultly_app;
    END IF;
    -- The audit stream's queue (Slice 10.4, ADR-076): triggers fill it, and
    -- what's been sent goes.
    IF to_regclass('public.audit_stream_queue') IS NOT NULL THEN
        REVOKE INSERT, UPDATE ON audit_stream, audit_stream_queue FROM vaultly_app;
        GRANT DELETE ON audit_stream_queue TO vaultly_app;
    END IF;
    -- The instance audit log (Slice 7.4, ADR-064) is the operator's: the
    -- app may read it, never write or change it.
    IF to_regclass('public.instance_audit_logs') IS NOT NULL THEN
        REVOKE INSERT, UPDATE, DELETE, TRUNCATE ON instance_audit_logs FROM vaultly_app;
    END IF;
END $$;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO vaultly_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public REVOKE DELETE ON TABLES FROM vaultly_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE ON TABLES TO vaultly_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO vaultly_app;

-- The audit log is append-only for the app: read and insert only.
REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM vaultly_app;

-- No objects of its own: a role that can create temp tables can put
-- triggers on them, and run statements from inside a trigger. Revoked from
-- PUBLIC, which grants both by default.
DO $$
BEGIN
    EXECUTE format('REVOKE TEMPORARY ON DATABASE %I FROM PUBLIC', current_database());
    EXECUTE format('REVOKE TEMPORARY ON DATABASE %I FROM vaultly_app', current_database());
END $$;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;

-- The trash purge (Slice 6.5, ADR-059): the app can't delete a secret, but
-- the worker may run this one owner-defined function, which deletes only
-- secrets trashed over a day ago. EXECUTE is revoked from PUBLIC by its
-- migration; vaultly_app is the only role granted it.
DO $$
BEGIN
    IF to_regprocedure('public.purge_trashed_secrets(interval, integer)') IS NOT NULL THEN
        GRANT EXECUTE ON FUNCTION public.purge_trashed_secrets(interval, integer) TO vaultly_app;
    END IF;
    -- The same for vaults deleted over a day ago (ADR-085).
    IF to_regprocedure('public.purge_deleted_vaults(interval, integer)') IS NOT NULL THEN
        GRANT EXECUTE ON FUNCTION public.purge_deleted_vaults(interval, integer) TO vaultly_app;
    END IF;
    -- And for named ones, again only after a day in the trash (ADR-098).
    IF to_regprocedure('public.delete_from_trash(uuid, uuid[], uuid[], uuid, inet, text)') IS NOT NULL THEN
        GRANT EXECUTE ON FUNCTION public.delete_from_trash(uuid, uuid[], uuid[], uuid, inet, text) TO vaultly_app;
    END IF;
END $$;

-- The audit log's retention (Slice 10.4, ADR-076): the app can't delete an
-- entry, but the worker may run this one owner-defined function, which
-- deletes only entries over 30 days old. And the stream is turned on and
-- off through another, which records it.
DO $$
BEGIN
    IF to_regprocedure('public.purge_audit_logs(interval, integer)') IS NOT NULL THEN
        GRANT EXECUTE ON FUNCTION public.purge_audit_logs(interval, integer) TO vaultly_app;
        GRANT EXECUTE ON FUNCTION public.set_audit_stream(boolean) TO vaultly_app;
    END IF;
END $$;

-- Instance admins' actions (Slice 9.3, ADR-071): the app writes the
-- instance audit log only through this owner-defined function, which
-- checks the actor is a live instance admin. EXECUTE is revoked from PUBLIC
-- by its migration.
DO $$
BEGIN
    IF to_regprocedure('public.record_instance_admin_action(uuid, text, uuid, jsonb)') IS NOT NULL THEN
        GRANT EXECUTE ON FUNCTION public.record_instance_admin_action(uuid, text, uuid, jsonb) TO vaultly_app;
    END IF;
END $$;

-- Migration bookkeeping belongs to the owner.
DO $$
BEGIN
    IF to_regclass('public.schema_migrations') IS NOT NULL THEN
        REVOKE ALL ON schema_migrations FROM vaultly_app;
    END IF;
END $$;
