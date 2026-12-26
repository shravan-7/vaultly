# Vaultly — Database Schema

**Version:** 1.0
**Last Updated:** 2026-05-16
**Database:** PostgreSQL 17
**Migration tool:** golang-migrate/migrate v4

---

## Table of Contents

1. [Conventions](#1-conventions)
2. [Extensions](#2-extensions)
3. [Enums](#3-enums)
4. [Tables](#4-tables)
   - 4.1 [users](#41-users)
   - 4.2 [oauth_accounts](#42-oauth_accounts)
   - 4.3 [refresh_tokens](#43-refresh_tokens)
   - 4.3a [revoked_access_tokens](#43a-revoked_access_tokens)
   - 4.4 [workspaces](#44-workspaces)
   - 4.5 [workspace_memberships](#45-workspace_memberships)
   - 4.6 [workspace_invites](#46-workspace_invites)
   - 4.7 [vaults](#47-vaults)
   - 4.8 [vault_memberships](#48-vault_memberships)
   - 4.9 [secrets](#49-secrets)
   - 4.10 [secret_versions](#410-secret_versions)
   - 4.11 [access_requests](#411-access_requests)
   - 4.12 [share_links](#412-share_links)
   - 4.13 [audit_logs](#413-audit_logs)
   - 4.16 [service_accounts and service_account_tokens](#416-service_accounts-and-service_account_tokens)
5. [Materialized View](#5-materialized-view)
6. [Indexes Summary](#6-indexes-summary)
7. [Foreign Key Map](#7-foreign-key-map)
8. [Migration File Naming](#8-migration-file-naming)

---

## 1. Conventions

- All primary keys are `UUID` generated via `gen_random_uuid()` (pgcrypto extension).
- All timestamps are `TIMESTAMPTZ` stored in UTC.
- Soft deletes use a `deleted_at TIMESTAMPTZ` column — NULL means the row is active.
- Every tenant-scoped table carries a `workspace_id UUID NOT NULL` column.
- All `sqlc` queries must include `WHERE workspace_id = $1` for tenant-scoped tables — no exceptions.
- Column ordering per table: `id` → business columns → FK columns → audit columns (`created_at`, `updated_at`, `deleted_at`).
- `TEXT` is preferred over `VARCHAR(n)` for string columns unless a hard length limit is a business rule.
- Boolean columns default to `FALSE` unless the inverse is the safe default.

---

## 2. Extensions

```sql
-- 000001_extensions.up.sql
CREATE EXTENSION IF NOT EXISTS "pgcrypto";  -- gen_random_uuid()
CREATE EXTENSION IF NOT EXISTS "citext";    -- case-insensitive text for emails
```

---

## 3. Enums

```sql
-- 000002_enums.up.sql

-- app_env_type was dropped by 000051 (nothing used it).

CREATE TYPE workspace_type AS ENUM ('personal', 'org');

-- workspace_plan ('free', 'pro') was dropped by 000032 (ADR-056: no plans).

CREATE TYPE workspace_role AS ENUM ('owner', 'admin', 'member', 'viewer');
-- 000039 adds 'reader', which only service accounts hold (Slice 8.1, ADR-065).

CREATE TYPE secret_type AS ENUM (
    'password',
    'api_key',
    'env_file',
    'ssh_key',
    'db_credential'
);
-- 000041 adds 'secure_note' (Slice 9.2, ADR-069).

CREATE TYPE secret_status AS ENUM ('active', 'expired', 'trashed');

CREATE TYPE environment_tag AS ENUM ('production', 'staging', 'development', 'other');

CREATE TYPE access_request_status AS ENUM ('pending', 'approved', 'rejected', 'expired');

CREATE TYPE oauth_provider AS ENUM ('google', 'github');
-- 000043 (Slice 9.4, ADR-072): the operator's OpenID Connect provider.
ALTER TYPE oauth_provider ADD VALUE 'oidc';
```

---

## 4. Tables

### 4.1 users

Stores all registered user accounts regardless of auth method.

```sql
-- 000003_users.up.sql

CREATE TABLE users (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    email               CITEXT      NOT NULL,
    password_hash       TEXT,                           -- NULL for OAuth-only accounts
    full_name           TEXT        NOT NULL DEFAULT '',
    avatar_url          TEXT,

    -- Email verification
    email_verified_at   TIMESTAMPTZ,                    -- NULL = not yet verified

    -- TOTP 2FA
    totp_secret_enc     TEXT,                           -- AES-256-GCM encrypted TOTP secret; NULL if not set up
    totp_enabled        BOOLEAN     NOT NULL DEFAULT FALSE,

    -- Email OTP 2FA
    email_otp_enabled   BOOLEAN     NOT NULL DEFAULT FALSE,

    -- Email OTP lockout
    email_otp_attempts  INT         NOT NULL DEFAULT 0,
    email_otp_locked_until TIMESTAMPTZ,                 -- NULL = not locked

    -- Has a passkey (000052; user_passkeys has them)
    passkeys_enabled    BOOLEAN     NOT NULL DEFAULT FALSE,

    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ                     -- soft delete
);

CREATE UNIQUE INDEX users_email_unique_idx
    ON users (email)
    WHERE deleted_at IS NULL;

CREATE INDEX users_deleted_at_idx ON users (deleted_at);
```

**Notes:**

- `email` uses `CITEXT` so lookups are case-insensitive without explicit `LOWER()` calls.
- `password_hash` is NULL for users who signed up through a provider (Google, GitHub or single sign-on) only.
- `totp_secret_enc` stores the TOTP secret encrypted with the master key — it is never stored plaintext.
- `kind` (000040) is `person` or `service` (Slice 8.1, ADR-065). A service account has no password (`users_service_no_password_chk`), an address under `service-accounts.vaultly.invalid`, and is verified at creation. Lookups by email find people only.
- A deleted account is a tombstone (Slice 7.2, ADR-062): `deleted_at` is set, `email` is emptied, `full_name` becomes "Deleted user", and the password and two-factor columns are cleared. The row stays so vaults, secrets, versions and share links keep their `created_by`; the partial unique index lets the address register again.

---

### 4.2 oauth_accounts

Links a user to a sign-in identity at a provider (Slice 4.6, ADR-053). Matching is by the provider's stable subject id, never by email. Provider tokens aren't stored: only the identity is needed, so there's nothing to encrypt or leak. An account made by signing up with Google has `users.password_hash` NULL until its owner sets a password.

```sql
-- 000025_oauth_accounts.up.sql

CREATE TABLE oauth_accounts (
    id                UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id           UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    provider          oauth_provider NOT NULL,          -- enum from 000002: google, github; oidc (000043)
    provider_user_id  TEXT        NOT NULL,             -- the provider's subject (stable)
    email             CITEXT      NOT NULL,             -- the identity's email when linked (display only)
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- An identity belongs to one account, and an account links one identity
    -- per provider.
    CONSTRAINT oauth_accounts_identity_key UNIQUE (provider, provider_user_id),
    CONSTRAINT oauth_accounts_user_provider_key UNIQUE (user_id, provider)
);
```

Sign-in flows in progress (state, nonce, PKCE verifier, browser binding) and the callback's hand-off live in Redis for 10 and 2 minutes, keyed by hashes (`oauth:state:*`, `oauth:handoff:*`), not in Postgres.

---

### 4.3 refresh_tokens

Tracks active refresh tokens. Rotated on every use — old token is immediately revoked.

```sql
-- 000005_refresh_tokens.up.sql

CREATE TABLE refresh_tokens (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash  TEXT        NOT NULL,                   -- bcrypt hash of the opaque token
    expires_at  TIMESTAMPTZ NOT NULL,
    revoked_at  TIMESTAMPTZ,                            -- NULL = still valid
    rotated_at  TIMESTAMPTZ,                            -- set when revoked by rotation (000015, ADR-037)
    family_id   UUID        NOT NULL DEFAULT gen_random_uuid(), -- the session: new at sign-in, kept on rotation (000024, ADR-051)
    session_started_at TIMESTAMPTZ NOT NULL DEFAULT now(), -- when the family began, carried through rotation (000037)
    signed_out_at TIMESTAMPTZ,                          -- set on every row of a family its owner signed out (000037, ADR-063)
    ip_address  INET,
    user_agent  TEXT,

    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX refresh_tokens_token_hash_idx ON refresh_tokens (token_hash);
CREATE INDEX refresh_tokens_expires_at_idx        ON refresh_tokens (expires_at);
CREATE INDEX refresh_tokens_family_idx            ON refresh_tokens (user_id, family_id);
```

**Notes:**

- A background job (or on-demand cleanup) should purge rows where `expires_at < now()` and `revoked_at IS NOT NULL` to keep this table lean.
- On refresh: look up by `token_hash`, verify `revoked_at IS NULL AND expires_at > now()`, then immediately set `revoked_at = rotated_at = now()` and insert a new row. A token with `rotated_at` under 10 seconds old is a concurrent refresh, not a replay (ADR-037); mass revocation clears `rotated_at`.

---

### 4.3b user_devices

The browsers an account has signed in from (Slice 7.3, ADR-063), by the `vaultly_device` cookie stored as its SHA-256. A sign-in from one not listed emails the owner when `users.notify_new_sign_in` is on (it is by default).

```sql
-- 000037_active_sessions.up.sql
CREATE TABLE user_devices (
    user_id       UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    device_hash   TEXT        NOT NULL,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_seen_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, device_hash)
);
```

### 4.3a revoked_access_tokens

Denylist of individually revoked access-token `jti`s (logout). Together with
`users.access_tokens_revoked_at`, it lets a stateless JWT be rejected before its
`exp`. See ADR-024.

```sql
-- apps/api/migrations/000007_access_token_revocation.up.sql

CREATE TABLE revoked_access_tokens (
    jti         UUID        PRIMARY KEY,
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    expires_at  TIMESTAMPTZ NOT NULL,                   -- the token's own exp; row is purgeable after this
    revoked_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX revoked_access_tokens_expires_at_idx ON revoked_access_tokens (expires_at);
CREATE INDEX revoked_access_tokens_user_id_idx    ON revoked_access_tokens (user_id);

ALTER TABLE users
    ADD COLUMN access_tokens_revoked_at TIMESTAMPTZ;    -- per-user cutoff; NULL = none
```

Instance administration (Slice 9.3, ADR-071, migration 000042) adds two more:

```sql
ALTER TABLE users
    ADD COLUMN is_instance_admin BOOLEAN NOT NULL DEFAULT FALSE,  -- the first live account; then whoever an admin promotes
    ADD COLUMN disabled_at       TIMESTAMPTZ,                     -- set: no session can be made, every token is refused
    ADD CONSTRAINT users_admin_is_person CHECK (NOT is_instance_admin OR kind = 'person'),
    ADD CONSTRAINT users_disabled_is_person CHECK (disabled_at IS NULL OR kind = 'person');
```

A disabled account is refused by the per-request revocation query, and `CreateRefreshToken` inserts nothing for it.

**Notes:**

- A row is only needed until `expires_at`. After that, signature validation rejects the token anyway. Expired rows are removed by the worker's scheduled token purge (`CRON_PURGE_SCHEDULE`, ADR-029), along with expired password-reset and email-verification tokens. Expired refresh tokens are kept while their user still has a live session (reuse detection needs them), with a 90-day cap.
- `users.access_tokens_revoked_at` is the per-user cutoff set by a password change (inside the ADR-019 transaction). Every access token with `iat <=` the cutoff is rejected. The cutoff only moves forward (`GREATEST`).
- The auth middleware checks both in a single query per authenticated request (`CheckAccessToken`), which also reads the user for the gates after it.

---

### 4.4 workspaces

Represents both personal workspaces and organisation workspaces. In Milestone 1
every workspace is `type='org'`, and the owner is its only principal
(ADR-030). The `plan` column was dropped by 000032: there are no plans
(ADR-056).

```sql
-- 000008_workspaces.up.sql

CREATE TABLE workspaces (
    id          UUID            PRIMARY KEY DEFAULT gen_random_uuid(),

    name        TEXT            NOT NULL,
    slug        TEXT            NOT NULL,           -- URL-safe identifier, e.g. "acme-corp"
    type        workspace_type  NOT NULL DEFAULT 'org',
    owner_id    UUID            NOT NULL REFERENCES users (id),
    logo_url    TEXT,

    created_at  TIMESTAMPTZ     NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ     NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ,

    -- Where it may be used from (000053, ADR-083). Empty: anywhere.
    people_ip_ranges          CIDR[] NOT NULL DEFAULT '{}',
    service_account_ip_ranges CIDR[] NOT NULL DEFAULT '{}',

    CONSTRAINT workspaces_name_length_chk CHECK (char_length(btrim(name)) BETWEEN 1 AND 64),
    CONSTRAINT workspaces_slug_format_chk CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(slug) BETWEEN 2 AND 48)
);

-- Slugs are global addresses; names are unique per owner, case-insensitively.
CREATE UNIQUE INDEX workspaces_slug_unique_idx
    ON workspaces (slug)
    WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX workspaces_owner_name_unique_idx
    ON workspaces (owner_id, lower(name))
    WHERE deleted_at IS NULL;

CREATE INDEX workspaces_owner_id_idx  ON workspaces (owner_id);
CREATE INDEX workspaces_deleted_at_idx ON workspaces (deleted_at);
```

---

### 4.5 workspace_memberships

Maps users to workspaces with a role (Slice 2.3, ADR-041). One live row per
user per workspace; leaving or removal sets `removed_at`, and rows are never
deleted. Every workspace's owner (`workspaces.owner_id`) holds its one live
`owner` membership, enforced by the database.

```sql
-- 000018_workspace_memberships.up.sql

CREATE TABLE workspace_memberships (
    id            UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID            NOT NULL REFERENCES workspaces (id),
    user_id       UUID            NOT NULL REFERENCES users (id),
    role          workspace_role  NOT NULL,
    invited_by    UUID            REFERENCES users (id),   -- NULL for the creating owner
    joined_at     TIMESTAMPTZ     NOT NULL DEFAULT now(),
    removed_at    TIMESTAMPTZ,                             -- NULL = live member

    CONSTRAINT workspace_memberships_removed_after_joined_chk
        CHECK (removed_at IS NULL OR removed_at >= joined_at)
);

CREATE UNIQUE INDEX workspace_memberships_live_idx
    ON workspace_memberships (workspace_id, user_id) WHERE removed_at IS NULL;
CREATE UNIQUE INDEX workspace_memberships_one_owner_idx
    ON workspace_memberships (workspace_id) WHERE role = 'owner' AND removed_at IS NULL;
CREATE INDEX workspace_memberships_user_idx
    ON workspace_memberships (user_id) WHERE removed_at IS NULL;
```

Triggers:

- `workspace_memberships_guard` (BEFORE UPDATE): only `role` and
  `removed_at` change, and a removed membership is final.
- `workspaces_owner_is_member` / `workspace_memberships_owner_is_member`
  (deferred constraint triggers): at commit, the user `workspaces.owner_id`
  names holds the workspace's live `owner` membership.

---

### 4.6 workspace_invites

Invitations to a workspace (Slice 2.5, ADR-043). Single-use, tied to an email
address; never deleted (accepting sets `accepted_at`, cancelling `revoked_at`).

```sql
-- 000019_workspace_invites.up.sql

CREATE TABLE workspace_invites (
    id            UUID            PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID            NOT NULL REFERENCES workspaces (id),
    email         CITEXT          NOT NULL,
    role          workspace_role  NOT NULL,
    token_hash    TEXT            NOT NULL,                -- SHA-256 of the emailed token (ADR-011)
    invited_by    UUID            NOT NULL REFERENCES users (id),
    expires_at    TIMESTAMPTZ     NOT NULL,
    accepted_at   TIMESTAMPTZ,
    accepted_by   UUID            REFERENCES users (id),
    revoked_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ     NOT NULL DEFAULT now(),

    CONSTRAINT workspace_invites_role_chk CHECK (role <> 'owner'),
    CONSTRAINT workspace_invites_one_ending_chk CHECK (accepted_at IS NULL OR revoked_at IS NULL),
    CONSTRAINT workspace_invites_accepted_by_chk CHECK ((accepted_at IS NULL) = (accepted_by IS NULL))
);

-- 000057_invite_vaults.up.sql: the vaults the person gets as they join.
ALTER TABLE workspace_invites
    ADD COLUMN access_days INTEGER,    -- how long, from joining; NULL: until revoked
    ADD CONSTRAINT workspace_invites_access_days_chk CHECK (access_days BETWEEN 1 AND 365);

CREATE TABLE workspace_invite_vaults (
    invite_id UUID NOT NULL REFERENCES workspace_invites (id) ON DELETE CASCADE,
    vault_id  UUID NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    PRIMARY KEY (invite_id, vault_id)
);

CREATE UNIQUE INDEX workspace_invites_token_hash_idx ON workspace_invites (token_hash);
-- One open (neither accepted nor revoked) invite per address per workspace.
CREATE UNIQUE INDEX workspace_invites_open_idx
    ON workspace_invites (workspace_id, email)
    WHERE accepted_at IS NULL AND revoked_at IS NULL;
CREATE INDEX workspace_invites_workspace_idx ON workspace_invites (workspace_id, created_at DESC);
```

---

### 4.7 vaults

Groups of secrets within a workspace (ADR-031).

```sql
-- 000009_vaults.up.sql

CREATE TABLE vaults (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    workspace_id    UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    name            TEXT        NOT NULL,
    description     TEXT        NOT NULL DEFAULT '',
    color           TEXT        NOT NULL DEFAULT '#6366f1',   -- hex color for UI badge
    created_by      UUID        NOT NULL REFERENCES users (id),

    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ,

    CONSTRAINT vaults_name_length_chk CHECK (char_length(btrim(name)) BETWEEN 1 AND 64),
    CONSTRAINT vaults_description_length_chk CHECK (char_length(description) <= 500),
    CONSTRAINT vaults_color_format_chk CHECK (color ~ '^#[0-9a-f]{6}$')
);

CREATE INDEX vaults_workspace_id_idx  ON vaults (workspace_id);
CREATE INDEX vaults_deleted_at_idx    ON vaults (deleted_at);

-- Unique vault name per workspace (case-insensitive, among non-deleted vaults)
CREATE UNIQUE INDEX vaults_name_workspace_unique_idx
    ON vaults (workspace_id, lower(name))
    WHERE deleted_at IS NULL;
```

A deleted vault, or one in a deleted workspace, can be restored until
`purge_deleted_vaults()` deletes it with all it holds (migration 000056,
ADR-085). For every role but the owner a trigger sets `deleted_at` on both
tables, so the app can't backdate it.

---

### 4.8 vault_memberships

Vault access grants (Slice 3.1, ADR-044). Owners and admins open every vault in their workspace; members and viewers open only the vaults they hold a live grant for. A grant is live while it is unrevoked and unexpired. Rows are never deleted: granting again after a revoke is a new row.

```sql
-- 000020_vault_memberships.up.sql

CREATE TABLE vault_memberships (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID        NOT NULL REFERENCES workspaces (id),
    vault_id      UUID        NOT NULL REFERENCES vaults (id),
    user_id       UUID        NOT NULL REFERENCES users (id),
    granted_by    UUID        NOT NULL REFERENCES users (id),
    expires_at    TIMESTAMPTZ,                -- NULL: permanent
    revoked_at    TIMESTAMPTZ,                -- set on revoke (and by 3.3's expiry job)
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),

    CONSTRAINT vault_memberships_expiry_after_grant_chk
        CHECK (expires_at IS NULL OR expires_at > created_at),
    CONSTRAINT vault_memberships_revoked_after_grant_chk
        CHECK (revoked_at IS NULL OR revoked_at >= created_at)
);

-- One unrevoked grant of their own per person per vault (as of 000060).
CREATE UNIQUE INDEX vault_memberships_live_idx
    ON vault_memberships (vault_id, user_id)
    WHERE revoked_at IS NULL AND group_id IS NULL;

CREATE INDEX vault_memberships_user_idx
    ON vault_memberships (workspace_id, user_id)
    WHERE revoked_at IS NULL;
```

**Why expiry isn't in the unique index:** an earlier version of this document used `WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())`. Postgres refuses that, because an index predicate must be immutable and `now()` isn't. The index therefore covers unrevoked grants. A grant past its expiry but not yet revoked still holds the slot, so granting again revokes it first (the service does this in the same transaction), and 3.3's expiry job revokes expired grants.

**Expiry is enforced by the access check, not by a job.** `can_open_vault(vault_id, user_id)` is the one access predicate. The service's per-request check uses it, and so does every workspace-wide read (vault list, tags, share link list, workspace secret counts). Access therefore ends at the instant `expires_at` passes:

```sql
CREATE FUNCTION can_open_vault(p_vault_id UUID, p_user_id UUID) RETURNS boolean
LANGUAGE plpgsql STABLE AS $$  -- 000073: keeps its plan; as SQL it was planned on every call
BEGIN
    RETURN EXISTS (
        SELECT 1
        FROM vaults v
        JOIN workspace_memberships m
          ON m.workspace_id = v.workspace_id AND m.user_id = p_user_id AND m.removed_at IS NULL
        JOIN users u ON u.id = m.user_id AND u.disabled_at IS NULL  -- 000071
        WHERE v.id = p_vault_id
          AND (m.role IN ('owner', 'admin')
               OR EXISTS (SELECT 1 FROM vault_memberships g
                          WHERE g.vault_id = v.id AND g.user_id = p_user_id
                            AND g.revoked_at IS NULL
                            AND (g.expires_at IS NULL OR g.expires_at > now())))
    );
END;
$$;
```

**Guard trigger:** a grant's identity (workspace, vault, user, granter, group, creation time) never changes. Only `expires_at` and `revoked_at` move, and a revoked grant is final.

**Expiry job (Slice 3.3, ADR-046):** migration 000022 adds `warned_at TIMESTAMPTZ`, when the "access ends soon" email was claimed (at most one per grant; changing the expiry clears it), and an index for the job:

```sql
-- 000022_vault_access_expiry.up.sql
ALTER TABLE vault_memberships ADD COLUMN warned_at TIMESTAMPTZ;

CREATE INDEX vault_memberships_expiry_idx
    ON vault_memberships (expires_at)
    WHERE revoked_at IS NULL AND expires_at IS NOT NULL;
```

### 4.8b groups, group_members, group_vaults

People who get the same vaults (ADR-090). What a group gives is a `vault_memberships` row per person and vault, with its `group_id`, so `can_open_vault` needs no change. A deleted group's row stays, for the grants that name it; its people and vaults go.

```sql
-- 000060_groups.up.sql
CREATE TABLE groups (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID        NOT NULL REFERENCES workspaces (id),
    name         TEXT        NOT NULL,       -- 1 to 64 characters
    created_by   UUID        NOT NULL REFERENCES users (id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ
);
CREATE UNIQUE INDEX groups_name_idx ON groups (workspace_id, lower(name)) WHERE deleted_at IS NULL;

CREATE TABLE group_members (
    group_id   UUID        NOT NULL REFERENCES groups (id),
    user_id    UUID        NOT NULL REFERENCES users (id),
    added_by   UUID        NOT NULL REFERENCES users (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, user_id)
);

CREATE TABLE group_vaults (
    group_id   UUID        NOT NULL REFERENCES groups (id),
    vault_id   UUID        NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    added_by   UUID        NOT NULL REFERENCES users (id),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (group_id, vault_id)
);

ALTER TABLE vault_memberships ADD COLUMN group_id UUID REFERENCES groups (id);
-- One unrevoked grant per person and vault for each group that gives it.
CREATE UNIQUE INDEX vault_memberships_group_idx
    ON vault_memberships (group_id, vault_id, user_id)
    WHERE revoked_at IS NULL AND group_id IS NOT NULL;
-- can_open_vault's lookup, for grants of either kind.
CREATE INDEX vault_memberships_open_idx
    ON vault_memberships (vault_id, user_id)
    WHERE revoked_at IS NULL;
```

The job locks due grants with `FOR UPDATE SKIP LOCKED`, so overlapping runs never handle a grant twice. It sets `revoked_at` and moves the request named by `access_request_id` to `expired`.

**Backfill:** the migration gives every live member and viewer a permanent grant to every live vault, with the workspace owner as `granted_by`. Until then every member could open every vault, so nobody loses access on deploy.

---

### 4.9 secrets

Stores secret metadata. Sensitive field values live in `secret_versions`, not here.

```sql
-- 000010_secrets.up.sql

CREATE TABLE secrets (
    id                  UUID            PRIMARY KEY DEFAULT gen_random_uuid(),

    vault_id            UUID            NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    workspace_id        UUID            NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    type                secret_type     NOT NULL,

    -- Plaintext metadata (safe for display and search)
    label               TEXT            NOT NULL,
    description         TEXT            NOT NULL DEFAULT '',
    tags                TEXT[]          NOT NULL DEFAULT '{}',
    environment_tag     environment_tag NOT NULL DEFAULT 'other',

    -- Points to the latest version; updated on every save
    current_version_id  UUID,                           -- FK added after secret_versions table is created

    expires_at          TIMESTAMPTZ,                    -- NULL = no expiry
    status              secret_status   NOT NULL DEFAULT 'active',

    created_by          UUID            NOT NULL REFERENCES users (id),
    created_at          TIMESTAMPTZ     NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ     NOT NULL DEFAULT now(),
    deleted_at          TIMESTAMPTZ,                    -- set when trashed
    expiry_warned_at    TIMESTAMPTZ,                    -- 000028: the 7-day warning's claim; cleared when expires_at changes
    origin_id           UUID,                           -- 000058: the secret a copy was first made from (ADR-088); no FK, so it outlives it
    rotate_every_days   INTEGER,                        -- 000059: how often its values should change (ADR-089); 1 to 3650
    rotated_at          TIMESTAMPTZ NOT NULL DEFAULT now(), -- 000059: when a value was last one it never had before
    rotation_warned_at  TIMESTAMPTZ,                    -- 000059: the reminder's claim; cleared when the values or interval change

    CONSTRAINT secrets_label_length_chk CHECK (char_length(btrim(label)) BETWEEN 1 AND 128),
    CONSTRAINT secrets_description_length_chk CHECK (char_length(description) <= 1000),
    CONSTRAINT secrets_tags_count_chk CHECK (cardinality(tags) <= 20),
    CONSTRAINT secrets_trash_consistent_chk CHECK ((status = 'trashed') = (deleted_at IS NOT NULL))
);

CREATE INDEX secrets_workspace_id_idx   ON secrets (workspace_id);
-- 000029 (Slice 5.4): search and the list's sort. pg_trgm makes ILIKE '%x%' use
-- an index for 3 or more characters; secret_tags_text(tags) is an IMMUTABLE
-- wrapper that joins the tags into one string so they can be indexed too.
CREATE INDEX secrets_label_trgm_idx       ON secrets USING gin (label gin_trgm_ops);
CREATE INDEX secrets_description_trgm_idx ON secrets USING gin (description gin_trgm_ops);
CREATE INDEX secrets_tags_trgm_idx        ON secrets USING gin (secret_tags_text(tags) gin_trgm_ops);
CREATE INDEX secrets_vault_updated_idx    ON secrets (vault_id, updated_at DESC, id);
CREATE INDEX secrets_current_version_id_idx ON secrets (current_version_id); -- the purge (000055)
CREATE INDEX secrets_status_idx         ON secrets (status);
CREATE INDEX secrets_expires_at_idx     ON secrets (expires_at)
    WHERE expires_at IS NOT NULL AND status = 'active';
CREATE INDEX secrets_deleted_at_idx     ON secrets (deleted_at);
CREATE INDEX secrets_tags_idx           ON secrets USING GIN (tags);
```

---

### 4.10 secret_versions

Immutable version history for each secret. Sensitive fields stored as a single AES-256-GCM encrypted blob.

```sql
-- 000011_secret_versions.up.sql

CREATE TABLE secret_versions (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    secret_id       UUID        NOT NULL REFERENCES secrets (id) ON DELETE CASCADE,
    workspace_id    UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,

    version_number  INT         NOT NULL CHECK (version_number >= 1),  -- auto-incremented per secret
    version_label   TEXT,                               -- optional human-readable tag (e.g. "pre-rotation")

    -- Encrypted payload: base64(nonce || ciphertext)
    -- Plaintext is a JSON object containing all type-specific sensitive fields
    fields_enc      TEXT        NOT NULL,

    created_by      UUID        NOT NULL REFERENCES users (id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    -- 000031 (Slice 5.6): the version a restore copied; NULL for an edit's.
    -- The composite FK (with UNIQUE (secret_id, id)) refuses a source from another
    -- secret; NO ACTION, so deleting a secret removes all its versions together.
    -- Immutable like the rest: the secret_versions_immutable trigger covers it.
    restored_from_version_id UUID,
    -- 000057: when the oldest of its secret values was first used in this secret
    -- (ADR-087). NULL on versions from before; those count from the secret's creation.
    values_since    TIMESTAMPTZ DEFAULT now()
    -- No updated_at or deleted_at — versions are immutable and never deleted individually
);

-- Enforce sequential version numbers per secret
CREATE UNIQUE INDEX secret_versions_number_unique_idx
    ON secret_versions (secret_id, version_number);

CREATE INDEX secret_versions_workspace_id_idx ON secret_versions (workspace_id);

-- Back-reference FK from secrets to current version
ALTER TABLE secrets
    ADD CONSTRAINT secrets_current_version_id_fk
    FOREIGN KEY (current_version_id)
    REFERENCES secret_versions (id)
    ON DELETE SET NULL
    DEFERRABLE INITIALLY DEFERRED;
```

**Encrypted payload format:**

The `fields_enc` column stores `"v2:k<key id>:" + base64(12-byte-nonce || ciphertext || tag)`, sealed with the secret's and the version's ids as GCM associated data (ADR-032, ADR-038); values from before key ids have no `k<id>:` and are master key 1's (ADR-058). Values without the `v2:` prefix are refused. Versions are immutable apart from `version_label`, deleted only with their secret, and `secrets.current_version_id` must be the newest version (triggers, migration 000017, ADR-039). The one exception: the owner role may replace `fields_enc` alone, with `vaultly.reencrypt` set, to re-encrypt under a new master key (migration 000033, ADR-058). The plaintext being encrypted is a JSON object whose shape is determined by the secret's `type`:

```json
// type = password
{ "username": "admin", "password": "s3cr3t", "oneTimeKey": "", "url": "https://example.com", "notes": "" }

// type = api_key
{ "service": "Stripe", "key": "sk_live_...", "environment": "production", "notes": "" }

// type = env_file
{ "environment": "staging", "content": "DATABASE_URL=postgres://..." }

// type = ssh_key
{ "privateKey": "-----BEGIN...", "publicKey": "ssh-rsa ...", "passphrase": "", "host": "10.0.0.1", "username": "ubuntu" }

// type = db_credential
{ "host": "db.example.com", "port": "5432", "database": "myapp", "username": "app_user", "password": "s3cr3t", "sslMode": "require", "notes": "" }

// type = secure_note
{ "content": "Safe combination: ..." }

// any type, with custom fields (Slice 9.2, ADR-069): the list rides in the
// same map under "$custom", as a JSON string; absent when there are none
{ "password": "s3cr3t", "username": "admin", "url": "", "notes": "",
  "$custom": "[{\"name\":\"PIN\",\"value\":\"1234\",\"hidden\":true}]" }
```

---

### 4.11 access_requests

Tracks requests by members to access vaults they are not currently members of.

```sql
-- 000013_access_requests.up.sql

CREATE TABLE access_requests (
    id                  UUID                    PRIMARY KEY DEFAULT gen_random_uuid(),

    workspace_id        UUID                    NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    vault_id            UUID                    NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    requester_id        UUID                    NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    reviewed_by         UUID                    REFERENCES users (id),  -- NULL until reviewed

    status              access_request_status   NOT NULL DEFAULT 'pending',

    -- Set on approval
    ttl_hours           INT,                    -- NULL = permanent grant
    grant_expires_at    TIMESTAMPTZ,            -- computed from ttl_hours at approval time

    -- Set on rejection
    rejection_reason    TEXT,

    created_at          TIMESTAMPTZ             NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ             NOT NULL DEFAULT now()
);

-- Prevent duplicate pending requests from the same user for the same vault
CREATE UNIQUE INDEX access_requests_pending_unique_idx
    ON access_requests (workspace_id, vault_id, requester_id)
    WHERE status = 'pending';

CREATE INDEX access_requests_workspace_id_idx   ON access_requests (workspace_id);
CREATE INDEX access_requests_vault_id_idx       ON access_requests (vault_id);
CREATE INDEX access_requests_requester_id_idx   ON access_requests (requester_id);
CREATE INDEX access_requests_status_idx         ON access_requests (status);
CREATE INDEX access_requests_grant_expires_idx  ON access_requests (grant_expires_at)
    WHERE grant_expires_at IS NOT NULL AND status = 'approved';
```

---

### 4.11b saved_filters

Slice 5.5. A person's named secret-list filters, private to them and kept per
workspace; a NULL `vault_id` is a filter for workspace search.

```sql
-- 000030_saved_filters.up.sql
CREATE TABLE saved_filters (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    user_id      UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    vault_id     UUID        REFERENCES vaults (id) ON DELETE CASCADE,
    name         TEXT        NOT NULL,                       -- 1-64 characters
    filters      JSONB       NOT NULL,                       -- q, types, environments, statuses, tags, tagMatch
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT saved_filters_name_key UNIQUE NULLS NOT DISTINCT (workspace_id, user_id, vault_id, name)
);
```

At most 25 per person per workspace (enforced by the service under an advisory
lock). The app role may DELETE from this table: members delete their own, and
removing a member deletes theirs.

### 4.11c secret_favorites

The secrets someone keeps at hand (ADR-091), private to them.

```sql
-- 000061_secret_favorites.up.sql
CREATE TABLE secret_favorites (
    workspace_id UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    user_id      UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    secret_id    UUID        NOT NULL REFERENCES secrets (id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, secret_id)
);
CREATE INDEX secret_favorites_secret_idx ON secret_favorites (secret_id);
```

At most 50 per person per workspace. Removing a member deletes theirs. What
someone opened last isn't stored apart: it's read from their own `secret.viewed`
entries in `audit_logs`, which `audit_logs_opened_idx` (000062) serves.

### 4.11c-2 vault_pins

The vaults someone keeps at the top of their list (ADR-096), private to them. Built like
`secret_favorites`: at most 50 per person per workspace, and removing a member deletes theirs.

```sql
-- 000067_vault_pins.up.sql
CREATE TABLE vault_pins (
    workspace_id UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    user_id      UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    vault_id     UUID        NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, vault_id)
);
CREATE INDEX vault_pins_vault_idx ON vault_pins (vault_id);
```

### 4.11d secret_requests

Links for someone without an account to send a secret with (ADR-092).

```sql
-- 000063_secret_requests.up.sql
CREATE TABLE secret_requests (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    vault_id     UUID        NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    type         secret_type NOT NULL,
    label        TEXT        NOT NULL,
    message      TEXT        NOT NULL DEFAULT '',
    token_hash   TEXT        NOT NULL UNIQUE,    -- SHA-256 (hex); the token itself is never stored
    created_by   UUID        NOT NULL REFERENCES users (id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at   TIMESTAMPTZ NOT NULL,
    withdrawn_at TIMESTAMPTZ,
    answered_at  TIMESTAMPTZ
);
```

The nightly share link purge deletes those that ended over 30 days ago.

### 4.12 share_links

Signed, time-limited links for cross-org secret sharing. No Vaultly account required to view.

```sql
-- 000013_share_links.up.sql

CREATE TABLE share_links (
    id                  UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    workspace_id        UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    secret_id           UUID        NOT NULL REFERENCES secrets (id) ON DELETE CASCADE,
    secret_version_id   UUID        NOT NULL REFERENCES secret_versions (id) ON DELETE CASCADE,

    token_hash          TEXT        NOT NULL,           -- SHA-256 hash of the URL token
    password_hash       TEXT,                           -- bcrypt hash of optional link password; NULL if no password

    max_views           INT,                            -- NULL = unlimited views
    view_count          INT         NOT NULL DEFAULT 0,

    expires_at          TIMESTAMPTZ NOT NULL,
    revoked_at          TIMESTAMPTZ,                    -- NULL = still active
    created_by          UUID        NOT NULL REFERENCES users (id),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),

    last_viewed_at      TIMESTAMPTZ,                    -- 000026: set with view_count
    notify_on_view      BOOLEAN     NOT NULL DEFAULT false, -- 000026: email the creator on a view
    last_notified_at    TIMESTAMPTZ,                    -- 000026: claim for the 5-minute email throttle
    failed_unlocks      INT         NOT NULL DEFAULT 0, -- 000027: wrong passwords ever; capped at 700 (ADR-055)
    recipient           VARCHAR(100) NOT NULL DEFAULT '', -- 000072: who it's for, in its maker's words

    CONSTRAINT share_links_max_views_chk CHECK (max_views IS NULL OR max_views BETWEEN 1 AND 1000),
    CONSTRAINT share_links_view_count_chk CHECK (view_count >= 0 AND (max_views IS NULL OR view_count <= max_views))
);

CREATE UNIQUE INDEX share_links_token_hash_idx      ON share_links (token_hash);
CREATE INDEX share_links_workspace_id_idx           ON share_links (workspace_id, created_at DESC);
CREATE INDEX share_links_secret_id_idx              ON share_links (secret_id);
CREATE INDEX share_links_secret_version_id_idx      ON share_links (secret_version_id); -- the purge (000054)
CREATE INDEX share_links_expires_at_idx             ON share_links (expires_at)
    WHERE revoked_at IS NULL;
```

```sql
-- 000026_share_link_activity.up.sql: what the creator sees of a link's views.
CREATE TABLE share_link_views (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    share_link_id UUID        NOT NULL REFERENCES share_links (id) ON DELETE CASCADE,
    viewed_at     TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    ip_address    INET,
    user_agent    TEXT
);
CREATE INDEX share_link_views_link_time_idx ON share_link_views (share_link_id, viewed_at DESC, id DESC);
```

A view row is written in the same transaction as the `view_count` increment
and the `share_link.viewed` audit event, so the three agree. A link without a
view limit keeps its newest 1,000 rows (older ones are deleted in that
transaction, so the app role may DELETE from this table); rows go with their
link when the purge job deletes it (30 days after it ends, ADR-036).

**Access logic (service layer):**
A share link is valid when: `revoked_at IS NULL AND expires_at > now() AND (max_views IS NULL OR view_count < max_views)`.
A view is spent atomically (`UPDATE … SET view_count = view_count + 1 WHERE <valid> RETURNING`). If a password is set (`password_hash IS NOT NULL`), the caller must first unlock via `/unlock` and present the returned unlock token (ADR-036). A link also stops working when its secret is trashed or its vault/workspace deleted.

---

### 4.13 audit_logs

Append-only event log. Rows are never updated, and deleted only by the operator's retention (`AUDIT_RETENTION_DAYS`, ADR-076).

```sql
-- 000012_audit_logs.up.sql

CREATE TABLE audit_logs (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),

    workspace_id    UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    actor_id        UUID        REFERENCES users (id) ON DELETE SET NULL,  -- NULL for system events
    actor_email     TEXT,                           -- denormalised snapshot; preserved even if user is deleted

    action          TEXT        NOT NULL,           -- e.g. "secret.viewed", "access.approved"
    resource_type   TEXT        NOT NULL,           -- e.g. "secret", "vault", "member"
    resource_id     UUID,                           -- NULL for workspace-level events
    resource_label  TEXT,                           -- human-readable name at the time of the event

    ip_address      INET,
    user_agent      TEXT,
    metadata        JSONB       NOT NULL DEFAULT '{}',  -- action-specific extra fields

    created_at      TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
    -- No updated_at, no deleted_at — this table is append-only
);

-- Primary query pattern: workspace, newest first (keyset on created_at, id)
CREATE INDEX audit_logs_workspace_time_idx
    ON audit_logs (workspace_id, created_at DESC, id DESC);

-- Filter by actor
CREATE INDEX audit_logs_actor_time_idx -- 000069
    ON audit_logs (workspace_id, actor_id, created_at DESC);

-- Filter by resource
CREATE INDEX audit_logs_resource_idx
    ON audit_logs (workspace_id, resource_type, resource_id);

-- Filter by vault, and by person (000074, 000075). ListAuditLogs has the same
-- expressions: they're used only while the two agree.
CREATE INDEX audit_logs_about_vault_idx
    ON audit_logs (workspace_id, (CASE WHEN resource_type = 'vault' THEN resource_id::text ELSE metadata->>'vaultId' END), created_at DESC, id DESC)
    WHERE CASE WHEN resource_type = 'vault' THEN resource_id::text ELSE metadata->>'vaultId' END IS NOT NULL;
CREATE INDEX audit_logs_about_person_idx
    ON audit_logs (workspace_id, (CASE WHEN resource_type = 'member' THEN resource_id::text ELSE metadata->>'userId' END), created_at DESC, id DESC)
    WHERE CASE WHEN resource_type = 'member' THEN resource_id::text ELSE metadata->>'userId' END IS NOT NULL;

-- Filter by action type
CREATE INDEX audit_logs_action_idx
    ON audit_logs (workspace_id, action);
CREATE INDEX audit_logs_created_at_idx   -- the retention's purge (000048)
    ON audit_logs (created_at);
CREATE INDEX audit_logs_use_idx          -- the dashboard's activity (000065, ADR-094, ADR-095)
    ON audit_logs (workspace_id, created_at) INCLUDE (action, resource_id, actor_id)
    WHERE action IN ('secret.viewed', 'secret.version_viewed', 'secret.copied', 'secret.created',
                     'secret.updated', 'secret.version_restored', 'share_link.created')
       OR (action = 'secret.versions_compared' AND metadata->>'revealed' = 'true');

-- Append-only (ADR-035): a row trigger refuses UPDATE (except the users FK's
-- own ON DELETE SET NULL of actor_id) and DELETE, a statement trigger refuses
-- TRUNCATE, unless the transaction set vaultly.audit_purge = 'on' and both
-- the current and the login role have the table owner's privileges
-- (migrations 000014, 000016). One more way in (000047): the owner's
-- purge_audit_logs(older_than, batch_size), which vaultly_app may execute,
-- deletes rows over 30 days (720 hours) old. The trigger tells it by current_user being
-- the owner and pg_trigger_depth() = 1, which a cascade never has.
CREATE TRIGGER audit_logs_no_update_delete
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_logs_append_only();
CREATE TRIGGER audit_logs_no_truncate
    BEFORE TRUNCATE ON audit_logs
    FOR EACH STATEMENT EXECUTE FUNCTION audit_logs_append_only();
```

---

### 4.13a instance_audit_logs

What the operator and instance admins do to accounts (Slices 7.4 and 9.3, ADR-064, ADR-071). No workspace. Append-only for everyone, the owner included (a trigger refuses `UPDATE`, `DELETE` and `TRUNCATE`). The operator's commands, run as the owner, insert into it; the app role may only read it, and records an admin's act through `record_instance_admin_action(actor, action, target, metadata)` (migration 000042), an owner-defined `SECURITY DEFINER` function that refuses an actor who isn't a live, enabled instance admin and takes the actor's label and the target's email from `users`.

```sql
-- 000038_instance_audit_log.up.sql
CREATE TABLE instance_audit_logs (
    id             UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    actor_label    TEXT        NOT NULL,   -- e.g. "operator (migrate reset-2fa)"
    actor_id       UUID,                   -- an instance admin, when there is one
    action         TEXT        NOT NULL,   -- e.g. "user.two_factor_reset"
    target_user_id UUID,
    target_email   TEXT,                   -- snapshot
    metadata       JSONB       NOT NULL DEFAULT '{}',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
```

### 4.13b audit_stream, audit_stream_queue

What is still to be sent to the operator's log collector (Slice 10.4, ADR-076). While `audit_stream.enabled`, a trigger on `audit_logs` and `instance_audit_logs` queues each entry in its own transaction; the worker sends them in order and deletes them once the collector has them. The app role may read both tables and delete from the queue; it turns the stream on or off only with `set_audit_stream(boolean)`, an owner-defined `SECURITY DEFINER` function that records the change in `instance_audit_logs` and, when it's turned off, empties the queue but for that record.

```sql
-- 000047_audit_stream_retention.up.sql
CREATE TABLE audit_stream (
    only_row BOOLEAN PRIMARY KEY DEFAULT TRUE CHECK (only_row),
    enabled  BOOLEAN NOT NULL DEFAULT FALSE
);
CREATE TABLE audit_stream_queue (
    id              BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    audit_log_id    UUID REFERENCES audit_logs (id) ON DELETE CASCADE,
    instance_log_id UUID REFERENCES instance_audit_logs (id) ON DELETE CASCADE,
    CONSTRAINT audit_stream_queue_one_entry CHECK (num_nonnulls(audit_log_id, instance_log_id) = 1)
);
```

### 4.14 vault_exports

Vault export requests (Slice 6.6, ADR-060). The worker builds the file and stores it (`EXPORT_STORAGE`); the row holds where, never the contents or the ZIP's password. Rows and files are deleted 7 days after the request (`expires_at`); the app role may delete them.

```sql
CREATE TABLE vault_exports (
    id            UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id  UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    vault_id      UUID        NOT NULL REFERENCES vaults (id) ON DELETE CASCADE,
    requested_by  UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    format        TEXT        NOT NULL CHECK (format IN ('zip', 'env')),
    status        TEXT        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'ready', 'failed')),
    storage_key   TEXT,
    file_name     TEXT,
    size_bytes    BIGINT,
    secret_count  INT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    ready_at      TIMESTAMPTZ,
    expires_at    TIMESTAMPTZ NOT NULL DEFAULT now() + interval '7 days',
    CONSTRAINT vault_exports_ready_chk CHECK ((status = 'ready') = (storage_key IS NOT NULL AND ready_at IS NOT NULL))
);
-- One export being prepared at a time per person and vault.
CREATE UNIQUE INDEX vault_exports_one_pending_idx ON vault_exports (vault_id, requested_by) WHERE status = 'pending';
```

### 4.15 email_change_tokens

A requested email change waiting for the new address to confirm it (Slice 7.2, ADR-062). The link goes to `new_email`; only following it changes `users.email`. Single use, 24 hours, only the token's SHA-256 stored; a new request retires the old link. The worker purges expired rows, so the app role may delete them.

```sql
-- 000036_account_self_service.up.sql
CREATE TABLE email_change_tokens (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    new_email   CITEXT      NOT NULL,
    token_hash  TEXT        NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX email_change_tokens_token_hash_idx ON email_change_tokens (token_hash);
CREATE INDEX email_change_tokens_user_id_idx           ON email_change_tokens (user_id);
```

### 4.16 service_accounts and service_account_tokens

Non-person members for scripts and CI (Slice 8.1, ADR-065). The account is a `users` row of kind `service`; this table ties it to its one workspace. Its membership is an ordinary `workspace_memberships` row with role `member` or `reader`.

```sql
-- 000040_service_accounts.up.sql

CREATE TABLE service_accounts (
    user_id      UUID        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    workspace_id UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    created_by   UUID        REFERENCES users (id) ON DELETE SET NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at   TIMESTAMPTZ
);

CREATE TABLE service_account_tokens (
    id                 UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    service_account_id UUID        NOT NULL REFERENCES service_accounts (user_id) ON DELETE CASCADE,
    workspace_id       UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    name               TEXT        NOT NULL,           -- 1–100 characters
    token_hash         BYTEA       NOT NULL,           -- SHA-256 of the token; unique
    prefix             TEXT        NOT NULL,           -- its first 12 characters
    expires_at         TIMESTAMPTZ,                    -- NULL: never
    last_used_at       TIMESTAMPTZ,                    -- written at most once a minute
    created_by         UUID        REFERENCES users (id) ON DELETE SET NULL,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    revoked_at         TIMESTAMPTZ
);
```

**Notes:**

- Neither is ever deleted by the app: an account is soft-deleted (with its `users` row, which keeps its name for the audit log), and a token is revoked.
- `workspace_invites_role_chk` (000040) refuses `owner` and `reader`: nobody is invited as a reader.

### 4.17 notifications and notification_preferences

Slice 10.1, ADR-073. One row per person per event; which kinds they also want
by email (no row: yes).

```sql
-- 000044_notifications.up.sql
CREATE TABLE notifications (
    id           UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id      UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    workspace_id UUID        REFERENCES workspaces (id) ON DELETE CASCADE,  -- NULL: about the account
    kind         TEXT        NOT NULL,                       -- CHECK: the eight kinds
    actor_id     UUID        REFERENCES users (id) ON DELETE SET NULL,  -- who did it; name and address are read from there
    subject_id   UUID,                                       -- the request, invite, vault or secret
    data         JSONB       NOT NULL DEFAULT '{}'::jsonb,   -- what the app shows; never a secret's value or label
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    read_at      TIMESTAMPTZ
);
CREATE TABLE notification_preferences (
    user_id    UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       TEXT        NOT NULL,
    email      BOOLEAN     NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, kind)
);
```

The app role may DELETE from both: the worker purges notifications after 90
days, leaving a workspace deletes its own, and deleting an account deletes
its notifications and preferences.

### 4.18 webhooks and webhook_deliveries

Slice 10.2, ADR-074. Where a workspace's audit events are sent, and each
event's delivery.

```sql
-- 000045_webhooks.up.sql
CREATE TABLE webhooks (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    workspace_id    UUID        NOT NULL REFERENCES workspaces (id) ON DELETE CASCADE,
    name            TEXT        NOT NULL,
    format          TEXT        NOT NULL DEFAULT 'json',  -- json, slack, discord, teams (000046, Slice 10.3)
    host            TEXT        NOT NULL,              -- what's shown of the URL
    config_enc      TEXT        NOT NULL,              -- the URL and signing secret, sealed with the master key
    events          TEXT[]      NOT NULL,              -- audit actions
    enabled         BOOLEAN     NOT NULL DEFAULT true,
    disabled_reason TEXT,                              -- failing or gone; NULL when a person turned it off
    failing_since   TIMESTAMPTZ,                       -- first failure since the last success
    url_version     INT         NOT NULL DEFAULT 1,    -- goes up when the URL changes
    created_by      UUID        REFERENCES users (id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at      TIMESTAMPTZ
);
CREATE TABLE webhook_deliveries (
    id              UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    webhook_id      UUID        NOT NULL REFERENCES webhooks (id) ON DELETE CASCADE,
    audit_log_id    UUID        REFERENCES audit_logs (id) ON DELETE CASCADE,  -- NULL: a test
    event           TEXT        NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending',  -- pending, delivered, failed
    attempts        INT         NOT NULL DEFAULT 0,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    claimed_until   TIMESTAMPTZ,                             -- a worker is sending it, until then at most
    last_attempt_at TIMESTAMPTZ,
    response_status INT,
    response_body   TEXT,                                    -- its first 1,024 bytes
    error           TEXT,
    duration_ms     INT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp()
);
```

`audit_logs_queue_webhooks` (`AFTER INSERT ON audit_logs`) inserts a delivery
for every enabled webhook of the workspace that chose the action, unless the
workspace is deleted (its deletion is still sent). Because of the foreign
key, emptying `audit_logs` by hand takes `TRUNCATE … CASCADE`. The app
role may DELETE from both: the worker purges deliveries, and webhooks
deleted, after 30 days.

### 4.19 user_passkeys

Passkeys (000052, Slice 12.2, ADR-082). Public keys only: nothing here signs anyone in, so nothing is encrypted. Rows are deleted when a passkey is removed, when two-factor is reset and with the account.

```sql
CREATE TABLE user_passkeys (
    id               UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id          UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name             TEXT        NOT NULL CHECK (char_length(name) BETWEEN 1 AND 64),
    credential_id    BYTEA       NOT NULL,   -- unique
    public_key       BYTEA       NOT NULL,
    aaguid           BYTEA       NOT NULL,   -- the authenticator's model, zeros if it doesn't say
    transports       TEXT[]      NOT NULL DEFAULT '{}',
    sign_count       BIGINT      NOT NULL DEFAULT 0,
    backup_eligible  BOOLEAN     NOT NULL,   -- can be synced
    backed_up        BOOLEAN     NOT NULL,   -- is synced
    needs_password   BOOLEAN     NOT NULL DEFAULT false, -- the password changed: no sign-in alone
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at     TIMESTAMPTZ
);
```

`users.passkeys_enabled` says whether the account has any, so the owner and admin gate reads one row. The transactions that add and remove passkeys keep it, with the user's row locked.

### 4.20 email_verification_tokens

The links that confirm an email address. Each works once; the worker deletes used and expired ones.

```sql
CREATE TABLE email_verification_tokens (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash  TEXT        NOT NULL,   -- SHA-256 of the link's token; unique
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,            -- NULL: not used yet
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### 4.21 password_resets

The links that reset a password (ADR-019), the same way.

```sql
CREATE TABLE password_resets (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token_hash  TEXT        NOT NULL,   -- SHA-256 of the link's token; unique
    expires_at  TIMESTAMPTZ NOT NULL,
    used_at     TIMESTAMPTZ,            -- NULL: not used yet
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

### 4.22 user_backup_codes

What signs someone in without their second factor (Slice 4.2, ADR-049). A row is deleted when its code is used, and all of them when new ones are made or the last second factor goes.

```sql
CREATE TABLE user_backup_codes (
    id          UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    code_hash   TEXT        NOT NULL,   -- unique
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
```

---

## 5. Materialized View

None. A `workspace_usage` view for plan limits was planned (ADR-007) and
never built; plans were dropped by ADR-056.

---

## 6. Indexes Summary

| Table                 | Index                                    | Columns                                              | Type   | Purpose                |
| --------------------- | ---------------------------------------- | ---------------------------------------------------- | ------ | ---------------------- |
| users                 | `users_email_unique_idx`                 | `email` WHERE `deleted_at IS NULL`                   | Unique | Login lookup           |
| users                 | `users_deleted_at_idx`                   | `deleted_at`                                         | B-tree | Soft-delete filtering  |
| oauth_accounts        | `oauth_accounts_identity_key`            | `provider, provider_user_id`                         | Unique | OAuth login lookup     |
| oauth_accounts        | `oauth_accounts_user_provider_key`       | `user_id, provider`                                  | Unique | User → accounts        |
| refresh_tokens        | `refresh_tokens_token_hash_idx`          | `token_hash`                                         | Unique | Token rotation lookup  |
| refresh_tokens        | `refresh_tokens_expires_at_idx`          | `expires_at`                                         | B-tree | Cleanup job            |
| revoked_access_tokens | `revoked_access_tokens_pkey`             | `jti`                                                | Unique | Per-request revocation check |
| revoked_access_tokens | `revoked_access_tokens_expires_at_idx`   | `expires_at`                                         | B-tree | Scheduled token purge  |
| revoked_access_tokens | `revoked_access_tokens_user_id_idx`      | `user_id`                                            | B-tree | FK cascade on user delete |
| workspaces            | `workspaces_slug_unique_idx`             | `slug` WHERE `deleted_at IS NULL`                    | Unique | Slug uniqueness        |
| workspaces            | `workspaces_owner_id_idx`                | `owner_id`                                           | B-tree | Owner lookup           |
| workspace_memberships | `workspace_memberships_unique_idx`       | `workspace_id, user_id` WHERE active                 | Unique | Duplicate prevention   |
| workspace_memberships | `workspace_memberships_workspace_id_idx` | `workspace_id`                                       | B-tree | Member list            |
| workspace_memberships | `workspace_memberships_user_id_idx`      | `user_id`                                            | B-tree | User's workspaces      |
| workspace_invites     | `workspace_invites_token_hash_idx`       | `token_hash`                                         | Unique | Invite acceptance      |
| vaults                | `vaults_name_workspace_unique_idx`       | `workspace_id, name` WHERE active                    | Unique | Name uniqueness        |
| vaults                | `vaults_workspace_id_idx`                | `workspace_id`                                       | B-tree | Vault list             |
| vault_memberships     | `vault_memberships_live_idx`             | `vault_id, user_id` WHERE unrevoked, no group        | Unique | One own grant per user |
| vault_memberships     | `vault_memberships_user_idx`             | `workspace_id, user_id` WHERE unrevoked              | B-tree | A person's grants      |
| vault_memberships     | `vault_memberships_open_idx`             | `vault_id, user_id` WHERE unrevoked                  | B-tree | Who can open a vault   |
| groups                | `groups_name_idx`                        | `workspace_id, lower(name)` WHERE not deleted        | Unique | One name per workspace |
| secrets               | `secrets_workspace_id_idx`               | `workspace_id`                                       | B-tree | Tenant scoping         |
| secrets               | `secrets_expires_at_idx`                 | `expires_at` WHERE active                            | B-tree | Expiry cron            |
| secrets               | `secrets_tags_idx`                       | `tags`                                               | GIN    | Tag filtering          |
| secret_versions       | `secret_versions_number_unique_idx`      | `secret_id, version_number`                          | Unique | Sequential versioning  |
| access_requests       | `access_requests_pending_unique_idx`     | `workspace_id, vault_id, requester_id` WHERE pending | Unique | Duplicate prevention   |
| access_requests       | `access_requests_grant_expires_idx`      | `grant_expires_at` WHERE approved                    | B-tree | TTL revoke job         |
| share_links           | `share_links_token_hash_idx`             | `token_hash`                                         | Unique | Link lookup            |
| share_links           | `share_links_expires_at_idx`             | `expires_at` WHERE active                            | B-tree | Expiry filtering       |
| audit_logs            | `audit_logs_workspace_time_idx`          | `workspace_id, created_at DESC`                      | B-tree | Primary query          |
| audit_logs            | `audit_logs_actor_time_idx`              | `workspace_id, actor_id, created_at DESC`            | B-tree | Filter by actor, last active |
| audit_logs            | `audit_logs_about_vault_idx`             | `workspace_id`, the vault, `created_at DESC, id DESC` | B-tree | One vault's history    |
| audit_logs            | `audit_logs_about_person_idx`            | `workspace_id`, the person, `created_at DESC, id DESC` | B-tree | One person's history   |
| audit_logs            | `audit_logs_resource_idx`                | `workspace_id, resource_type, resource_id`           | B-tree | Filter by resource     |
| audit_logs            | `audit_logs_action_idx`                  | `workspace_id, action`                               | B-tree | Filter by action       |
| notifications         | `notifications_user_idx`                 | `user_id, created_at DESC, id DESC`                  | B-tree | A person's newest      |
| notifications         | `notifications_unread_idx`               | `user_id` WHERE unread                               | B-tree | Unread count           |
| notifications         | `notifications_subject_idx`              | `subject_id` WHERE unread                            | B-tree | Settling               |
| notifications         | `notifications_workspace_idx`            | `workspace_id` WHERE unread                          | B-tree | Settling a workspace's |
| notifications         | `notifications_created_idx`              | `created_at`                                         | B-tree | Scheduled purge        |
| webhooks              | `webhooks_workspace_idx`                 | `workspace_id` WHERE not deleted                     | B-tree | A workspace's webhooks |
| webhook_deliveries    | `webhook_deliveries_due_idx`             | `webhook_id, next_attempt_at` WHERE pending          | B-tree | Claiming what's due    |
| webhook_deliveries    | `webhook_deliveries_claimed_idx`         | `webhook_id` WHERE claimed                           | B-tree | Limits on what is on its way |
| webhook_deliveries    | `webhook_deliveries_recent_idx`          | `webhook_id, created_at DESC, id DESC`               | B-tree | The latest shown       |
| webhook_deliveries    | `webhook_deliveries_audit_idx`           | `audit_log_id`                                       | B-tree | Cascade                |
| webhook_deliveries    | `webhook_deliveries_created_idx`         | `created_at`                                         | B-tree | Scheduled purge        |
| workspace_usage       | `workspace_usage_pk`                     | `workspace_id`                                       | Unique | Concurrent refresh     |

---

## 7. Foreign Key Map

```mermaid
graph TD
    users --> oauth_accounts
    users --> refresh_tokens
    users --> workspaces
    users --> workspace_memberships_user["workspace_memberships (user_id)"]
    users --> workspace_memberships_invited["workspace_memberships (invited_by)"]
    users --> workspace_invites_invited["workspace_invites (invited_by)"]
    users --> vaults_created["vaults (created_by)"]
    users --> vault_memberships_user["vault_memberships (user_id)"]
    users --> vault_memberships_granted["vault_memberships (granted_by)"]
    users --> secrets_created["secrets (created_by)"]
    users --> secret_versions_created["secret_versions (created_by)"]
    users --> access_requests_requester["access_requests (requester_id)"]
    users --> access_requests_reviewed["access_requests (reviewed_by)"]
    users --> share_links_created["share_links (created_by)"]
    users --> audit_logs_actor["audit_logs (actor_id) SET NULL"]

    users --> notifications_user["notifications (user_id)"]
    users --> notifications_actor["notifications (actor_id) SET NULL"]
    users --> notification_preferences

    workspaces --> notifications_ws["notifications (workspace_id)"]
    workspaces --> webhooks_ws["webhooks (workspace_id)"]
    webhooks_ws --> webhook_deliveries
    workspaces --> workspace_memberships_ws["workspace_memberships (workspace_id)"]
    workspaces --> workspace_invites_ws["workspace_invites (workspace_id)"]
    workspaces --> vaults_ws["vaults (workspace_id)"]
    workspaces --> vault_memberships_ws["vault_memberships (workspace_id)"]
    workspaces --> secrets_ws["secrets (workspace_id)"]
    workspaces --> secret_versions_ws["secret_versions (workspace_id)"]
    workspaces --> access_requests_ws["access_requests (workspace_id)"]
    workspaces --> share_links_ws["share_links (workspace_id)"]
    workspaces --> audit_logs_ws["audit_logs (workspace_id)"]

    vaults --> vault_memberships_vault["vault_memberships (vault_id)"]
    vaults --> secrets_vault["secrets (vault_id)"]
    vaults --> access_requests_vault["access_requests (vault_id)"]

    secrets --> secret_versions_secret["secret_versions (secret_id)"]
    secrets --> secrets_current["secrets.current_version_id → secret_versions (DEFERRABLE)"]
    secrets --> share_links_secret["share_links (secret_id)"]

    secret_versions --> share_links_version["share_links (secret_version_id)"]
```

---

## 7a. Entity Relationship Diagram

```mermaid
erDiagram
    users {
        uuid id PK
        citext email
        text password_hash
        text full_name
        text avatar_url
        timestamptz email_verified_at
        text totp_secret_enc
        boolean totp_enabled
        boolean email_otp_enabled
        boolean passkeys_enabled
        int email_otp_attempts
        timestamptz email_otp_locked_until
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at
    }

    oauth_accounts {
        uuid id PK
        uuid user_id FK
        oauth_provider provider
        text provider_user_id
        citext email
        timestamptz created_at
    }

    refresh_tokens {
        uuid id PK
        uuid user_id FK
        text token_hash
        timestamptz expires_at
        timestamptz revoked_at
        inet ip_address
        text user_agent
        timestamptz created_at
    }

    workspaces {
        uuid id PK
        text name
        text slug
        workspace_type type
        uuid owner_id FK
        text logo_url
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at
    }

    workspace_memberships {
        uuid id PK
        uuid workspace_id FK
        uuid user_id FK
        workspace_role role
        uuid invited_by FK
        timestamptz joined_at
        timestamptz removed_at
    }

    workspace_invites {
        uuid id PK
        uuid workspace_id FK
        citext email
        workspace_role role
        text token_hash
        uuid invited_by FK
        timestamptz expires_at
        timestamptz accepted_at
        timestamptz created_at
    }

    vaults {
        uuid id PK
        uuid workspace_id FK
        text name
        text description
        text color
        uuid created_by FK
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at
    }

    vault_memberships {
        uuid id PK
        uuid vault_id FK
        uuid workspace_id FK
        uuid user_id FK
        uuid granted_by FK
        timestamptz expires_at
        timestamptz revoked_at
        timestamptz created_at
    }

    secrets {
        uuid id PK
        uuid vault_id FK
        uuid workspace_id FK
        secret_type type
        text label
        text description
        text_array tags
        environment_tag environment_tag
        uuid current_version_id FK
        timestamptz expires_at
        secret_status status
        uuid created_by FK
        timestamptz created_at
        timestamptz updated_at
        timestamptz deleted_at
    }

    secret_versions {
        uuid id PK
        uuid secret_id FK
        uuid workspace_id FK
        int version_number
        text version_label
        text fields_enc
        uuid created_by FK
        timestamptz created_at
    }

    access_requests {
        uuid id PK
        uuid workspace_id FK
        uuid vault_id FK
        uuid requester_id FK
        uuid reviewed_by FK
        access_request_status status
        int ttl_hours
        timestamptz grant_expires_at
        text rejection_reason
        timestamptz created_at
        timestamptz updated_at
    }

    share_links {
        uuid id PK
        uuid workspace_id FK
        uuid secret_id FK
        uuid secret_version_id FK
        text token_hash
        text password_hash
        int max_views
        int view_count
        timestamptz expires_at
        timestamptz revoked_at
        uuid created_by FK
        timestamptz created_at
    }

    audit_logs {
        uuid id PK
        uuid workspace_id FK
        uuid actor_id FK
        text actor_email
        text action
        text resource_type
        uuid resource_id
        text resource_label
        inet ip_address
        text user_agent
        jsonb metadata
        timestamptz created_at
    }

    users ||--o{ oauth_accounts : "has"
    users ||--o{ refresh_tokens : "has"
    users ||--o{ workspaces : "owns"
    users ||--o{ workspace_memberships : "belongs to"
    users ||--o{ workspace_invites : "invites"
    users ||--o{ vaults : "creates"
    users ||--o{ vault_memberships : "granted to"
    users ||--o{ secrets : "creates"
    users ||--o{ secret_versions : "creates"
    users ||--o{ access_requests : "requests / reviews"
    users ||--o{ share_links : "creates"
    users ||--o{ audit_logs : "acts in"

    workspaces ||--o{ workspace_memberships : "has"
    workspaces ||--o{ workspace_invites : "has"
    workspaces ||--o{ vaults : "contains"
    workspaces ||--o{ vault_memberships : "scopes"
    workspaces ||--o{ secrets : "scopes"
    workspaces ||--o{ secret_versions : "scopes"
    workspaces ||--o{ access_requests : "scopes"
    workspaces ||--o{ share_links : "scopes"
    workspaces ||--o{ audit_logs : "scopes"

    vaults ||--o{ vault_memberships : "grants access via"
    vaults ||--o{ secrets : "contains"
    vaults ||--o{ access_requests : "receives"

    secrets ||--o{ secret_versions : "versioned by"
    secrets ||--|| secret_versions : "current version"
    secrets ||--o{ share_links : "shared via"

    secret_versions ||--o{ share_links : "pinned by"
```

---

## 8. Migration File Naming

All migration files live in `apps/api/migrations/` and follow golang-migrate's sequential naming convention:

```
000001_extensions.up.sql
000001_extensions.down.sql
000002_enums.up.sql
000002_enums.down.sql
000003_users.up.sql
000003_users.down.sql
000004_oauth_accounts.up.sql
000004_oauth_accounts.down.sql
000005_refresh_tokens.up.sql
000005_refresh_tokens.down.sql
000006_workspaces.up.sql
000006_workspaces.down.sql
000007_workspace_memberships.up.sql
000007_workspace_memberships.down.sql
000008_workspace_invites.up.sql
000008_workspace_invites.down.sql
000009_vaults.up.sql
000009_vaults.down.sql
000010_vault_memberships.up.sql
000010_vault_memberships.down.sql
000011_secrets.up.sql
000011_secrets.down.sql
000012_secret_versions.up.sql
000012_secret_versions.down.sql
000013_access_requests.up.sql
000013_access_requests.down.sql
000014_share_links.up.sql
000014_share_links.down.sql
000015_audit_logs.up.sql
000015_audit_logs.down.sql
000016_workspace_usage_view.up.sql
000016_workspace_usage_view.down.sql
```

Every `.down.sql` must fully reverse its `.up.sql` counterpart. For example:

```sql
-- 000003_users.down.sql
DROP TABLE IF EXISTS users;

-- 000002_enums.down.sql
DROP TYPE IF EXISTS oauth_provider;
DROP TYPE IF EXISTS access_request_status;
DROP TYPE IF EXISTS environment_tag;
DROP TYPE IF EXISTS secret_status;
DROP TYPE IF EXISTS secret_type;
DROP TYPE IF EXISTS workspace_role;
DROP TYPE IF EXISTS workspace_type;
DROP TYPE IF EXISTS app_env_type;
```

---

_End of Document — Vaultly DATABASE_SCHEMA.md v1.0_
