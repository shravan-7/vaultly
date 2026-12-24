-- Access requests (Slice 3.2, ADR-045). Every transition is a guarded
-- UPDATE (WHERE status = 'pending'), so two reviewers acting at once can't
-- both win.

-- name: CreateAccessRequest :one
INSERT INTO access_requests (workspace_id, vault_id, requester_id, message)
VALUES (@workspace_id, @vault_id, @requester_id, @message)
RETURNING *;

-- name: CountRecentAccessRequests :one
-- The requester's new requests since a time, across workspaces: the
-- per-person budget.
SELECT count(*)::int
FROM access_requests
WHERE requester_id = @requester_id
  AND created_at > @since;

-- name: GetAccessRequest :one
SELECT r.*, v.name AS vault_name,
       (CASE WHEN u.deleted_at IS NOT NULL THEN 'Deleted user' ELSE u.email END)::text AS requester_email,
       u.full_name AS requester_name,
       (CASE WHEN rv.deleted_at IS NOT NULL THEN 'Deleted user' ELSE COALESCE(rv.email, '') END)::text AS reviewer_email
FROM access_requests r
JOIN vaults v ON v.id = r.vault_id
JOIN users u ON u.id = r.requester_id
LEFT JOIN users rv ON rv.id = r.reviewed_by
WHERE r.id = @id
  AND r.workspace_id = @workspace_id;

-- name: DecideAccessRequest :one
-- Approve or reject a pending request. No row: it isn't pending (or isn't
-- in this workspace).
UPDATE access_requests
SET status           = @status,
    reviewed_by      = @reviewed_by,
    reviewed_at      = now(),
    grant_expires_at = sqlc.narg(grant_expires_at),
    rejection_reason = @rejection_reason,
    updated_at       = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND status = 'pending'
RETURNING *;

-- name: WithdrawAccessRequest :one
-- The requester withdraws their own pending request. No row: not theirs,
-- or not pending.
UPDATE access_requests
SET status = 'withdrawn', updated_at = now()
WHERE id = @id
  AND workspace_id = @workspace_id
  AND requester_id = @requester_id
  AND status = 'pending'
RETURNING *;

-- name: ListAccessRequests :many
-- A workspace's requests, pending first, then newest first. requester_id
-- narrows it to one person's; status to one status. A pending request from
-- someone no longer a member is left out: nobody can act on it. decided
-- keeps those an owner or admin has decided on, the last decision first.
SELECT r.*, v.name AS vault_name,
       (CASE WHEN u.deleted_at IS NOT NULL THEN 'Deleted user' ELSE u.email END)::text AS requester_email,
       u.full_name AS requester_name,
       (CASE WHEN rv.deleted_at IS NOT NULL THEN 'Deleted user' ELSE COALESCE(rv.email, '') END)::text AS reviewer_email,
       count(*) OVER () AS total_count
FROM access_requests r
JOIN vaults v ON v.id = r.vault_id
JOIN users u ON u.id = r.requester_id
LEFT JOIN users rv ON rv.id = r.reviewed_by
WHERE r.workspace_id = @workspace_id
  AND v.deleted_at IS NULL
  AND (sqlc.narg(requester_id)::uuid IS NULL OR r.requester_id = sqlc.narg(requester_id)::uuid)
  AND (sqlc.narg(status)::access_request_status IS NULL OR r.status = sqlc.narg(status)::access_request_status)
  AND (r.status <> 'pending' OR EXISTS (
        SELECT 1 FROM workspace_memberships m
        WHERE m.workspace_id = r.workspace_id AND m.user_id = r.requester_id AND m.removed_at IS NULL))
  AND (NOT @decided::bool OR r.reviewed_at IS NOT NULL)
ORDER BY (r.status = 'pending') DESC, CASE WHEN @decided::bool THEN r.reviewed_at END DESC, r.created_at DESC, r.id
LIMIT @page_limit OFFSET @page_offset;

-- name: ExpireApprovedAccessRequest :execrows
-- The grant an approval made has run out (Slice 3.3).
UPDATE access_requests
SET status = 'expired',
    updated_at = now()
WHERE id = @id
  AND status = 'approved';

-- name: SetAccessRequestGrantExpiry :execrows
-- An admin extended or shortened the grant an approval made (Slice 3.3):
-- grant_expires_at follows it, so the requester sees when access ends.
UPDATE access_requests
SET grant_expires_at = sqlc.narg(grant_expires_at),
    updated_at = now()
WHERE id = @id
  AND status = 'approved';
