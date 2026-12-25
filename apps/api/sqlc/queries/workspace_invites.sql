-- Workspace invitations (Slice 2.5, ADR-043). "Open" means neither accepted
-- nor revoked; an open invite may still have expired.

-- name: CreateInvite :one
INSERT INTO workspace_invites (workspace_id, email, role, token_hash, invited_by, expires_at, access_days)
VALUES (@workspace_id, @email, @role, @token_hash, @invited_by, @expires_at, sqlc.narg(access_days))
RETURNING *;

-- name: AddInviteVaults :execrows
-- The vaults an invite opens (ADR-087): live ones of its workspace only.
INSERT INTO workspace_invite_vaults (invite_id, vault_id)
SELECT i.id, v.id
FROM workspace_invites i
JOIN vaults v ON v.workspace_id = i.workspace_id AND v.deleted_at IS NULL
WHERE i.id = @invite_id
  AND v.id = ANY (@vault_ids::uuid[]);

-- name: ListInviteVaults :many
-- The vaults those invites open that still exist.
SELECT iv.invite_id, v.id, v.name
FROM workspace_invite_vaults iv
JOIN vaults v ON v.id = iv.vault_id AND v.deleted_at IS NULL
WHERE iv.invite_id = ANY (@invite_ids::uuid[])
ORDER BY lower(v.name), v.id;

-- name: GetOpenInviteByEmail :one
SELECT *
FROM workspace_invites
WHERE workspace_id = @workspace_id
  AND email = @email
  AND accepted_at IS NULL
  AND revoked_at IS NULL;

-- name: GetOpenInvite :one
SELECT *
FROM workspace_invites
WHERE id = @id
  AND workspace_id = @workspace_id
  AND accepted_at IS NULL
  AND revoked_at IS NULL;

-- name: ListOpenInvites :many
-- The workspace's open invites, newest first, with who sent each.
SELECT i.id, i.workspace_id, i.email, i.role, i.invited_by, i.expires_at, i.created_at, i.access_days,
       u.full_name AS inviter_name, u.email AS inviter_email
FROM workspace_invites i
JOIN users u ON u.id = i.invited_by
WHERE i.workspace_id = @workspace_id
  AND i.accepted_at IS NULL
  AND i.revoked_at IS NULL
ORDER BY i.created_at DESC, i.id;

-- name: RevokeInvite :execrows
UPDATE workspace_invites
SET revoked_at = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND accepted_at IS NULL
  AND revoked_at IS NULL;

-- name: RevokeOpenInvitesBy :execrows
-- Ends the open invites one person sent in a workspace, except those for a
-- role in keep_roles: when they leave or are removed (keep nothing), or are
-- demoted (keep what the new role may still grant). Slice 2.6.
UPDATE workspace_invites
SET revoked_at = now()
WHERE workspace_id = @workspace_id
  AND invited_by = @invited_by
  AND accepted_at IS NULL
  AND revoked_at IS NULL
  AND NOT (role::text = ANY (@keep_roles::text[]));

-- name: RotateInviteToken :one
-- Resending: a new token and expiry; the old link stops working. Whoever
-- resends it now stands behind it.
UPDATE workspace_invites
SET token_hash = @token_hash,
    expires_at = @expires_at,
    invited_by = @invited_by
WHERE id = @id
  AND workspace_id = @workspace_id
  AND accepted_at IS NULL
  AND revoked_at IS NULL
RETURNING *;

-- name: GetInviteByTokenHash :one
-- The invite a link names, with what the invitee is shown: the workspace
-- and who invited them. Any state; the service decides what it allows.
SELECT i.id, i.workspace_id, i.email, i.role, i.invited_by, i.expires_at,
       i.accepted_at, i.revoked_at, i.created_at, i.access_days,
       w.name AS workspace_name, (w.deleted_at IS NOT NULL)::bool AS workspace_deleted,
       u.full_name AS inviter_name, u.email AS inviter_email, (u.disabled_at IS NOT NULL)::bool AS inviter_disabled
FROM workspace_invites i
JOIN workspaces w ON w.id = i.workspace_id
JOIN users u ON u.id = i.invited_by
WHERE i.token_hash = @token_hash;

-- name: GetInviteByID :one
-- The same, by id: from a notification (Slice 10.1), for the account the
-- invite's address belongs to.
SELECT i.id, i.workspace_id, i.email, i.role, i.invited_by, i.expires_at,
       i.accepted_at, i.revoked_at, i.created_at, i.access_days, i.token_hash,
       w.name AS workspace_name, (w.deleted_at IS NOT NULL)::bool AS workspace_deleted,
       u.full_name AS inviter_name, u.email AS inviter_email, (u.disabled_at IS NOT NULL)::bool AS inviter_disabled
FROM workspace_invites i
JOIN workspaces w ON w.id = i.workspace_id
JOIN users u ON u.id = i.invited_by
WHERE i.id = @id;

-- name: AcceptInvite :execrows
-- Single-use under concurrency: only one request can match an open,
-- unexpired invite, and only with its current token (a resend replaces it,
-- so a link read just before the resend can't still win). Not on the word of
-- someone disabled since (ADR-099).
UPDATE workspace_invites
SET accepted_at = now(),
    accepted_by = @accepted_by
WHERE workspace_invites.id = @id
  AND token_hash = @token_hash
  AND accepted_at IS NULL
  AND revoked_at IS NULL
  AND expires_at > now()
  AND EXISTS (SELECT 1 FROM users u WHERE u.id = workspace_invites.invited_by AND u.disabled_at IS NULL);

-- name: IsLiveMemberByEmail :one
SELECT EXISTS (
    SELECT 1
    FROM workspace_memberships m
    JOIN users u ON u.id = m.user_id
    WHERE m.workspace_id = @workspace_id
      AND u.email = @email
      AND m.removed_at IS NULL
)::bool;
