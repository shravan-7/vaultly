-- Active sessions (Slice 7.3, ADR-063). A session is a refresh-token family
-- (ADR-051); its live row is the newest, so it says when the session was
-- last used and from where.

-- name: ListUserSessions :many
-- One row per session: its newest live token.
SELECT * FROM (
    SELECT DISTINCT ON (family_id)
           family_id, session_started_at, created_at AS last_used_at, ip_address, user_agent
    FROM refresh_tokens
    WHERE user_id = @user_id
      AND revoked_at IS NULL
      AND expires_at > now()
    ORDER BY family_id, created_at DESC
) s
ORDER BY s.last_used_at DESC;

-- name: LockLiveSessionTokens :exec
-- Before signing sessions out: wait for any refresh of theirs in flight
-- (rotation locks the token it rotates), so the statement after this one,
-- with a fresh snapshot, sees and marks the token that refresh issued.
-- family_id NULL: every session of the user's.
SELECT id FROM refresh_tokens
WHERE user_id = @user_id
  AND revoked_at IS NULL
  AND (sqlc.narg(family_id)::uuid IS NULL OR family_id = sqlc.narg(family_id)::uuid)
ORDER BY id  -- one lock order, so two sign-outs can't deadlock
FOR UPDATE;

-- name: SignOutSession :execrows
-- Ends one live session of the user's: its tokens are revoked (no reuse
-- grace) and marked, so its access tokens stop at once. No rows: no such
-- live session of theirs.
UPDATE refresh_tokens t
SET revoked_at = COALESCE(t.revoked_at, now()),
    rotated_at = NULL,
    signed_out_at = now()
WHERE t.user_id = @user_id
  AND t.family_id = @family_id
  AND EXISTS (
    SELECT 1 FROM refresh_tokens live
    WHERE live.user_id = @user_id
      AND live.family_id = @family_id
      AND live.revoked_at IS NULL
      AND live.expires_at > now()
  );

-- name: SignOutOtherSessions :many
-- Ends every live session of the user's but keep_family. Returns the
-- families it ended.
WITH ended AS (
    SELECT DISTINCT r.family_id FROM refresh_tokens r
    WHERE r.user_id = @user_id
      AND r.family_id <> @keep_family
      AND r.revoked_at IS NULL
      AND r.expires_at > now()
)
UPDATE refresh_tokens t
SET revoked_at = COALESCE(t.revoked_at, now()),
    rotated_at = NULL,
    signed_out_at = now()
FROM ended
WHERE t.user_id = @user_id
  AND t.family_id = ended.family_id
RETURNING t.family_id;

-- name: HasOtherDevice :one
-- Whether the account has signed in from any browser but this one.
SELECT EXISTS (
    SELECT 1 FROM user_devices WHERE user_id = @user_id AND device_hash <> @device_hash
)::boolean AS has_other;

-- name: TouchUserDevice :one
-- Records a sign-in from a browser; true when it's the first from it.
INSERT INTO user_devices (user_id, device_hash)
VALUES (@user_id, @device_hash)
ON CONFLICT (user_id, device_hash) DO UPDATE SET last_seen_at = now()
RETURNING (xmax = 0)::boolean AS first_time;

-- name: SetNotifyNewSignIn :one
UPDATE users
SET notify_new_sign_in = @notify,
    updated_at = now()
WHERE id = @id
  AND deleted_at IS NULL
RETURNING *;

-- name: DeleteUserDevices :exec
-- A deleted account forgets its browsers (Slice 7.2).
DELETE FROM user_devices WHERE user_id = @user_id;
