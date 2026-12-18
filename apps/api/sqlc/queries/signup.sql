-- Signup policy (ADR-056).

-- name: LockSignups :exec
-- Serializes signups to the end of the transaction, so two "first accounts"
-- on an empty instance can't both be admitted.
SELECT pg_advisory_xact_lock(hashtextextended('vaultly:signup', 0));

-- name: AnyUserExists :one
-- Live accounts only: an instance whose every account was deleted
-- (Slice 7.2) is set up again by the next one.
SELECT EXISTS (SELECT 1 FROM users WHERE deleted_at IS NULL)::boolean AS exists;

-- name: HasPendingInvite :one
-- An open invitation (not accepted, revoked or expired) to a live workspace.
SELECT EXISTS (
    SELECT 1
    FROM workspace_invites wi
    JOIN workspaces w ON w.id = wi.workspace_id AND w.deleted_at IS NULL
    WHERE wi.email = @email
      AND wi.accepted_at IS NULL
      AND wi.revoked_at IS NULL
      AND wi.expires_at > now()
)::boolean AS invited;
