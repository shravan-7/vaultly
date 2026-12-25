-- Notification queries (Slice 10.1, ADR-073). What a person reads or
-- changes is scoped by user_id: notifications are private to them.

-- name: CreateNotifications :exec
-- One row per recipient. Service accounts and deleted accounts get none.
INSERT INTO notifications (user_id, workspace_id, kind, actor_id, subject_id, data)
SELECT u.id, sqlc.narg(workspace_id)::uuid, @kind::text, sqlc.narg(actor_id)::uuid, sqlc.narg(subject_id)::uuid, @data::jsonb
FROM users u
WHERE u.id = ANY (@user_ids::uuid[])
  AND u.kind = 'person'
  AND u.deleted_at IS NULL;

-- name: ListNotifications :many
-- Newest first. A deleted workspace's are left out: they lead nowhere.
SELECT n.*, COALESCE(w.name, '')::text AS workspace_name,
       COALESCE(a.full_name, '')::text AS actor_name,
       (CASE WHEN a.deleted_at IS NOT NULL THEN 'Deleted user' ELSE COALESCE(a.email, '') END)::text AS actor_email
FROM notifications n
LEFT JOIN workspaces w ON w.id = n.workspace_id
LEFT JOIN users a ON a.id = n.actor_id
WHERE n.user_id = @user_id
  AND w.deleted_at IS NULL
  AND (NOT @unread_only::bool OR n.read_at IS NULL)
ORDER BY n.created_at DESC, n.id DESC
LIMIT @row_limit OFFSET @row_offset;

-- name: CountNotifications :one
SELECT count(*)::int AS total,
       (count(*) FILTER (WHERE n.read_at IS NULL))::int AS unread
FROM notifications n
LEFT JOIN workspaces w ON w.id = n.workspace_id
WHERE n.user_id = @user_id
  AND w.deleted_at IS NULL;

-- name: MarkNotificationRead :execrows
-- Reading it again keeps the first time.
UPDATE notifications
SET read_at = COALESCE(read_at, now())
WHERE id = @id AND user_id = @user_id;

-- name: MarkAllNotificationsRead :execrows
UPDATE notifications
SET read_at = now()
WHERE user_id = @user_id AND read_at IS NULL;

-- name: SettleNotifications :many
-- What they were about has been dealt with: read, for everyone. Returns who
-- had them.
UPDATE notifications
SET read_at = now()
WHERE subject_id = @subject_id AND kind = @kind AND read_at IS NULL
RETURNING user_id;

-- name: SettleStaleNotifications :many
-- What nobody can act on any more, however that came about: an invitation
-- that has ended, or a request to review that isn't pending, is for a
-- deleted vault, is from someone who left, or was told to someone who can
-- no longer review. Returns who had them.
UPDATE notifications n
SET read_at = now()
WHERE n.workspace_id = @workspace_id
  AND n.read_at IS NULL
  AND ((n.kind = 'workspace_invited' AND NOT EXISTS (
            SELECT 1 FROM workspace_invites i
            WHERE i.id = n.subject_id AND i.accepted_at IS NULL AND i.revoked_at IS NULL))
    OR (n.kind = 'access_requested' AND NOT EXISTS (
            SELECT 1 FROM access_requests r
            JOIN vaults v ON v.id = r.vault_id AND v.deleted_at IS NULL
            JOIN workspace_memberships q ON q.workspace_id = r.workspace_id
                 AND q.user_id = r.requester_id AND q.removed_at IS NULL
            JOIN workspace_memberships m ON m.workspace_id = r.workspace_id
                 AND m.user_id = n.user_id AND m.removed_at IS NULL AND m.role IN ('owner', 'admin')
            WHERE r.id = n.subject_id AND r.status = 'pending')))
RETURNING n.user_id;

-- name: DeleteWorkspaceNotifications :exec
-- A person leaving or removed from a workspace.
DELETE FROM notifications
WHERE user_id = @user_id AND workspace_id = @workspace_id;

-- name: DeleteUserNotifications :exec
DELETE FROM notifications WHERE user_id = @user_id;

-- name: PurgeNotifications :execrows
DELETE FROM notifications WHERE created_at < @created_before;

-- name: ListNotificationPreferences :many
SELECT kind, email FROM notification_preferences WHERE user_id = @user_id;

-- name: SetNotificationPreference :exec
INSERT INTO notification_preferences (user_id, kind, email)
VALUES (@user_id, @kind, @email)
ON CONFLICT (user_id, kind) DO UPDATE
SET email = EXCLUDED.email, updated_at = now();

-- name: ListEmailMuted :many
-- Which of these people turned the kind's email off, or are disabled: they
-- hear nothing more of their workspaces (ADR-099).
SELECT u.id FROM users u
WHERE u.id = ANY (@user_ids::uuid[])
  AND (u.disabled_at IS NOT NULL
       OR EXISTS (SELECT 1 FROM notification_preferences p WHERE p.user_id = u.id AND p.kind = @kind AND NOT p.email));

-- name: DeleteUserNotificationPreferences :exec
DELETE FROM notification_preferences WHERE user_id = @user_id;
