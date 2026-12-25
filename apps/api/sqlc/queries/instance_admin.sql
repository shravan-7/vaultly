-- Instance administration (Slice 9.3, ADR-071). People only: service
-- accounts belong to their workspace, not to the instance's admins.

-- name: ListInstanceUsers :many
-- One page of live accounts, newest first, matching q (part of the email
-- or name) when given, with what an admin needs to help someone: how they
-- sign in, their second factors, when they were last seen (their latest
-- session refresh or sign-in) and their workspaces. Never a secret.
-- sso_unlinked keeps those who must still link single sign-on.
SELECT u.id, u.email, u.full_name, u.created_at, u.email_verified_at,
       (u.password_hash IS NOT NULL)::boolean AS has_password,
       u.totp_enabled, u.email_otp_enabled, u.passkeys_enabled, u.is_instance_admin, u.disabled_at,
       COALESCE((SELECT array_agg(oa.provider ORDER BY oa.provider)
                 FROM oauth_accounts oa WHERE oa.user_id = u.id), '{}')::text[] AS providers,
       (SELECT max(rt.created_at) FROM refresh_tokens rt WHERE rt.user_id = u.id)::timestamptz AS last_seen_at,
       COALESCE((SELECT array_agg(w.name ORDER BY w.name)
                 FROM workspace_memberships m
                 JOIN workspaces w ON w.id = m.workspace_id AND w.deleted_at IS NULL
                 WHERE m.user_id = u.id AND m.removed_at IS NULL), '{}')::text[] AS workspaces,
       COALESCE((SELECT array_agg(w.slug ORDER BY w.slug)
                 FROM workspaces w WHERE w.owner_id = u.id AND w.deleted_at IS NULL), '{}')::text[] AS owned_workspaces
FROM users u
WHERE u.deleted_at IS NULL
  AND u.kind = 'person'
  AND (sqlc.arg(q)::text = ''
       OR u.email ILIKE '%' || sqlc.arg(q)::text || '%'
       OR u.full_name ILIKE '%' || sqlc.arg(q)::text || '%')
  -- Who still has to link single sign-on (ADR-072): not admins, who don't.
  AND (NOT sqlc.arg(sso_unlinked)::boolean
       OR (NOT u.is_instance_admin
           AND NOT EXISTS (SELECT 1 FROM oauth_accounts oa WHERE oa.user_id = u.id AND oa.provider = 'oidc')))
ORDER BY u.created_at DESC, u.id DESC
LIMIT sqlc.arg(page_size)::int OFFSET sqlc.arg(page_offset)::int;

-- name: CountInstanceUsers :one
SELECT count(*)::int
FROM users u
WHERE u.deleted_at IS NULL
  AND u.kind = 'person'
  AND (sqlc.arg(q)::text = ''
       OR u.email ILIKE '%' || sqlc.arg(q)::text || '%'
       OR u.full_name ILIKE '%' || sqlc.arg(q)::text || '%')
  -- Who still has to link single sign-on (ADR-072): not admins, who don't.
  AND (NOT sqlc.arg(sso_unlinked)::boolean
       OR (NOT u.is_instance_admin
           AND NOT EXISTS (SELECT 1 FROM oauth_accounts oa WHERE oa.user_id = u.id AND oa.provider = 'oidc')));

-- name: SetUserDisabled :execrows
-- Disables or enables a live person. No row: gone, a service account,
-- already in that state, or an admin to disable (demoted first).
UPDATE users
SET disabled_at = CASE WHEN sqlc.arg(disabled)::boolean THEN now() ELSE NULL END,
    updated_at = now()
WHERE id = @id
  AND deleted_at IS NULL
  AND kind = 'person'
  AND (disabled_at IS NOT NULL) <> sqlc.arg(disabled)::boolean
  AND (NOT sqlc.arg(disabled)::boolean OR NOT is_instance_admin);

-- name: LockInstanceAdmins :exec
-- Serializes admin changes to the end of the transaction (ADR-071).
SELECT pg_advisory_xact_lock(hashtextextended('vaultly:instance-admins', 0));

-- name: SetInstanceAdmin :execrows
-- Promotes or demotes a live person. No row: gone, a service account, or
-- already so. Only an enabled account is promoted.
UPDATE users
SET is_instance_admin = sqlc.arg(admin)::boolean,
    updated_at = now()
WHERE id = @id
  AND deleted_at IS NULL
  AND kind = 'person'
  AND is_instance_admin <> sqlc.arg(admin)::boolean
  AND (NOT sqlc.arg(admin)::boolean OR disabled_at IS NULL);

-- name: RecordInstanceAdminAction :exec
-- Through the owner's function (000042): the app can't INSERT the log.
SELECT record_instance_admin_action(@actor::uuid, @act::text, @target::uuid, @meta::jsonb);

-- name: ListInstanceAuditLogs :many
-- Newest first, a page at a time (keyset on created_at, id).
SELECT id, actor_label, actor_id, action, target_user_id, target_email, metadata, created_at
FROM instance_audit_logs
WHERE (sqlc.narg(before_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(before_at)::timestamptz, sqlc.narg(before_id)::uuid))
ORDER BY created_at DESC, id DESC
LIMIT sqlc.arg(page_size)::int;
