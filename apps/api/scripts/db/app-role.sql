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

-- Ordinary data: read and write rows, never change the schema.
GRANT SELECT, INSERT, UPDATE, DELETE ON ALL TABLES IN SCHEMA public TO vaultly_app;
GRANT USAGE, SELECT ON ALL SEQUENCES IN SCHEMA public TO vaultly_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO vaultly_app;
ALTER DEFAULT PRIVILEGES IN SCHEMA public GRANT USAGE, SELECT ON SEQUENCES TO vaultly_app;

-- The audit log is append-only for the app: read and insert only.
REVOKE UPDATE, DELETE, TRUNCATE ON audit_logs FROM vaultly_app;

-- Migration bookkeeping belongs to the owner.
DO $$
BEGIN
    IF to_regclass('public.schema_migrations') IS NOT NULL THEN
        REVOKE ALL ON schema_migrations FROM vaultly_app;
    END IF;
END $$;
