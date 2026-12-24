-- Service accounts and their tokens (Slice 8.1, ADR-065).

-- name: CreateServiceAccountUser :one
-- The account's users row: no password, an address nobody receives mail
-- at, already verified (the email gate is for people).
INSERT INTO users (email, password_hash, full_name, kind, email_verified_at)
VALUES (@email, NULL, @full_name, 'service', now())
RETURNING id;

-- name: CreateServiceAccount :exec
INSERT INTO service_accounts (user_id, workspace_id, created_by)
VALUES (@user_id, @workspace_id, sqlc.narg(created_by));

-- name: ListServiceAccounts :many
-- A workspace's live service accounts, by name, with their live tokens and
-- live vault grants counted.
SELECT sa.user_id, sa.workspace_id, sa.created_at, u.full_name, m.role,
       COALESCE(cb.full_name, '')::text AS created_by_name,
       (SELECT count(*) FROM service_account_tokens t
         WHERE t.service_account_id = sa.user_id
           AND t.revoked_at IS NULL
           AND (t.expires_at IS NULL OR t.expires_at > now()))::int AS live_tokens,
       (SELECT count(DISTINCT g.vault_id) FROM vault_memberships g
         WHERE g.user_id = sa.user_id
           AND g.workspace_id = sa.workspace_id
           AND g.revoked_at IS NULL
           AND (g.expires_at IS NULL OR g.expires_at > now()))::int AS vault_grants,
       (SELECT max(t.last_used_at) FROM service_account_tokens t
         WHERE t.service_account_id = sa.user_id)::timestamptz AS last_used_at
FROM service_accounts sa
JOIN users u ON u.id = sa.user_id
JOIN workspace_memberships m
  ON m.workspace_id = sa.workspace_id
 AND m.user_id = sa.user_id
 AND m.removed_at IS NULL
LEFT JOIN users cb ON cb.id = sa.created_by
WHERE sa.workspace_id = @workspace_id
  AND sa.deleted_at IS NULL
ORDER BY lower(u.full_name), sa.user_id;

-- name: GetServiceAccount :one
-- One live account, with the list's columns.
SELECT sa.user_id, sa.workspace_id, sa.created_at, u.full_name, m.role,
       COALESCE(cb.full_name, '')::text AS created_by_name,
       (SELECT count(*) FROM service_account_tokens t
         WHERE t.service_account_id = sa.user_id
           AND t.revoked_at IS NULL
           AND (t.expires_at IS NULL OR t.expires_at > now()))::int AS live_tokens,
       (SELECT count(DISTINCT g.vault_id) FROM vault_memberships g
         WHERE g.user_id = sa.user_id
           AND g.workspace_id = sa.workspace_id
           AND g.revoked_at IS NULL
           AND (g.expires_at IS NULL OR g.expires_at > now()))::int AS vault_grants,
       (SELECT max(t.last_used_at) FROM service_account_tokens t
         WHERE t.service_account_id = sa.user_id)::timestamptz AS last_used_at
FROM service_accounts sa
JOIN users u ON u.id = sa.user_id
JOIN workspace_memberships m
  ON m.workspace_id = sa.workspace_id
 AND m.user_id = sa.user_id
 AND m.removed_at IS NULL
LEFT JOIN users cb ON cb.id = sa.created_by
WHERE sa.workspace_id = @workspace_id
  AND sa.user_id = @user_id
  AND sa.deleted_at IS NULL;

-- name: LockServiceAccount :one
-- Holds the account for a change or deletion until the transaction ends,
-- so a token isn't created for an account being deleted.
SELECT user_id
FROM service_accounts
WHERE workspace_id = @workspace_id
  AND user_id = @user_id
  AND deleted_at IS NULL
FOR UPDATE;

-- name: LockServiceAccountNames :exec
-- Serialises naming in a workspace, so two creates or renames racing for
-- one name can't both pass the check below. Released at commit.
SELECT pg_advisory_xact_lock(hashtextextended('service_account_names:' || sqlc.arg(workspace_id)::uuid::text, 0));

-- name: CountServiceAccountNamed :one
-- Live accounts in the workspace with this name, other than @except_id.
SELECT count(*)::int
FROM service_accounts sa
JOIN users u ON u.id = sa.user_id
WHERE sa.workspace_id = @workspace_id
  AND sa.deleted_at IS NULL
  AND lower(u.full_name) = lower(@full_name)
  AND sa.user_id <> @except_id;

-- name: RenameServiceAccount :exec
UPDATE users
SET full_name = @full_name, updated_at = now()
WHERE id = @user_id
  AND kind = 'service';

-- name: SoftDeleteServiceAccount :exec
-- The users row stays, with its name, so the audit log still says who
-- acted; it is deleted, so nothing finds it.
UPDATE service_accounts SET deleted_at = now()
WHERE user_id = @user_id AND deleted_at IS NULL;

-- name: SoftDeleteServiceAccountUser :exec
UPDATE users SET deleted_at = now(), updated_at = now()
WHERE id = @user_id AND kind = 'service' AND deleted_at IS NULL;

-- name: CreateServiceAccountToken :one
INSERT INTO service_account_tokens
    (service_account_id, workspace_id, name, token_hash, prefix, expires_at, created_by)
VALUES (@service_account_id, @workspace_id, @name, @token_hash, @prefix, sqlc.narg(expires_at), sqlc.narg(created_by))
RETURNING *;

-- name: ListServiceAccountTokens :many
-- Every token the account has had, live first, newest first.
SELECT t.*, COALESCE(cb.full_name, '')::text AS created_by_name
FROM service_account_tokens t
LEFT JOIN users cb ON cb.id = t.created_by
WHERE t.service_account_id = @service_account_id
  AND t.workspace_id = @workspace_id
ORDER BY (t.revoked_at IS NULL AND (t.expires_at IS NULL OR t.expires_at > now())) DESC,
         t.created_at DESC, t.id;

-- name: RevokeServiceAccountToken :one
UPDATE service_account_tokens
SET revoked_at = now()
WHERE id = @id
  AND service_account_id = @service_account_id
  AND workspace_id = @workspace_id
  AND revoked_at IS NULL
RETURNING *;

-- name: RevokeAllServiceAccountTokens :execrows
UPDATE service_account_tokens
SET revoked_at = now()
WHERE service_account_id = @service_account_id
  AND revoked_at IS NULL;

-- name: AuthenticateServiceAccountToken :one
-- The token behind a bearer value, if it still works: not revoked or
-- expired, its account and workspace live. Membership is checked after,
-- by RequireWorkspace.
SELECT t.id, t.service_account_id, t.workspace_id, t.last_used_at
FROM service_account_tokens t
JOIN service_accounts sa ON sa.user_id = t.service_account_id AND sa.deleted_at IS NULL
JOIN users u ON u.id = sa.user_id AND u.deleted_at IS NULL
JOIN workspaces w ON w.id = t.workspace_id AND w.deleted_at IS NULL
WHERE t.token_hash = @token_hash
  AND t.revoked_at IS NULL
  AND (t.expires_at IS NULL OR t.expires_at > now());

-- name: TouchServiceAccountToken :exec
-- Last used, at most once a minute: a write per request would be one per
-- secret a CI job reads.
UPDATE service_account_tokens
SET last_used_at = now()
WHERE id = @id
  AND (last_used_at IS NULL OR last_used_at < now() - interval '1 minute');
