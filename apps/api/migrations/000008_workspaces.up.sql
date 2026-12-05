-- Workspaces: the tenancy boundary for vaults and secrets (Slice 1.2, ADR-030).
--
-- Milestone 1 is single-user: the owner is the only principal, so there is no
-- workspace_memberships table yet (Milestone 2). type and plan use the
-- existing enums but every workspace is created as an 'org' on the 'free'
-- plan until plans and personal workspaces are wired.
CREATE TABLE workspaces (
    id          UUID            PRIMARY KEY DEFAULT gen_random_uuid(),

    name        TEXT            NOT NULL,
    slug        TEXT            NOT NULL,           -- URL-safe identifier, e.g. "acme-corp"
    type        workspace_type  NOT NULL DEFAULT 'org',
    plan        workspace_plan  NOT NULL DEFAULT 'free',
    owner_id    UUID            NOT NULL REFERENCES users (id),
    logo_url    TEXT,

    created_at  TIMESTAMPTZ     NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ     NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ,

    -- Defense in depth: the service validates both, the table refuses
    -- anything that slipped past it.
    CONSTRAINT workspaces_name_length_chk CHECK (char_length(btrim(name)) BETWEEN 1 AND 64),
    CONSTRAINT workspaces_slug_format_chk CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$' AND char_length(slug) BETWEEN 2 AND 48)
);

-- Slugs are global (they are addresses); names are unique per owner,
-- case-insensitively, so one user can't hold two "Acme" workspaces. Both only
-- among live rows, so a deleted workspace frees its slug and name.
CREATE UNIQUE INDEX workspaces_slug_unique_idx
    ON workspaces (slug)
    WHERE deleted_at IS NULL;

CREATE UNIQUE INDEX workspaces_owner_name_unique_idx
    ON workspaces (owner_id, lower(name))
    WHERE deleted_at IS NULL;

CREATE INDEX workspaces_owner_id_idx   ON workspaces (owner_id);
CREATE INDEX workspaces_deleted_at_idx ON workspaces (deleted_at);
