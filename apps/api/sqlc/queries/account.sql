-- Account self-service (Slice 7.2, ADR-062).

-- name: SetUserFullName :one
UPDATE users
SET full_name = @full_name,
    updated_at = now()
WHERE id = @id
  AND deleted_at IS NULL
RETURNING *;

-- name: RevokeEmailChangeTokens :exec
-- A new request retires the older links, so only the newest one works.
UPDATE email_change_tokens
SET used_at = now()
WHERE user_id = @user_id
  AND used_at IS NULL;

-- name: CreateEmailChangeToken :exec
INSERT INTO email_change_tokens (user_id, new_email, token_hash, expires_at)
VALUES (@user_id, @new_email, @token_hash, @expires_at);

-- name: ClaimEmailChangeToken :one
-- Spends a live token and returns what it changes. Conditional, so two
-- requests racing with one link can't both apply it.
UPDATE email_change_tokens
SET used_at = now()
WHERE token_hash = @token_hash
  AND used_at IS NULL
  AND expires_at > now()
RETURNING id, user_id, new_email::text AS new_email;

-- name: SetUserEmail :one
-- The new address is proven: the link sent to it was followed.
UPDATE users
SET email = @email,
    email_verified_at = now(),
    updated_at = now()
WHERE id = @id
  AND deleted_at IS NULL
RETURNING *;

-- name: DeleteUserRefreshTokens :exec
-- A deleted account's sessions go entirely, with the addresses and
-- browsers they recorded.
DELETE FROM refresh_tokens WHERE user_id = @user_id;

-- name: PurgeExpiredEmailChangeTokens :execrows
DELETE FROM email_change_tokens
WHERE expires_at < now();

-- name: LockOwnedWorkspaces :exec
-- Holds the user's live workspaces against anyone joining (who takes FOR
-- SHARE) until the account deletion commits.
SELECT id FROM workspaces
WHERE owner_id = @owner_id
  AND deleted_at IS NULL
FOR UPDATE;

-- name: ListOwnedWorkspacesWithOthers :many
-- The live workspaces the user owns that someone else also belongs to: an
-- account can't be deleted while it holds one (they transfer it first).
-- Service accounts don't count: they go with the workspace.
SELECT w.id, w.name
FROM workspaces w
WHERE w.owner_id = @user_id
  AND w.deleted_at IS NULL
  AND EXISTS (
    SELECT 1 FROM workspace_memberships m
    JOIN users u ON u.id = m.user_id
    WHERE m.workspace_id = w.id
      AND m.user_id <> @user_id
      AND m.removed_at IS NULL
      AND u.kind = 'person'
  )
ORDER BY w.name;

-- name: WithdrawAllAccessRequestsBy :execrows
-- A deleted account's pending requests (Slice 7.2).
UPDATE access_requests
SET status = 'withdrawn', updated_at = now()
WHERE requester_id = @requester_id
  AND status = 'pending';

-- name: DeleteUserBackupCodes :exec
DELETE FROM user_backup_codes WHERE user_id = @user_id;

-- name: DeleteUserOAuthAccounts :exec
DELETE FROM oauth_accounts WHERE user_id = @user_id;

-- name: DeleteAllSavedFiltersForUser :exec
DELETE FROM saved_filters WHERE user_id = @user_id;

-- The links a deleted account could still follow: resets and verifications
-- (email changes go through RevokeEmailChangeTokens).

-- name: RevokeUserPasswordResets :exec
UPDATE password_resets SET used_at = now()
WHERE user_id = @user_id AND used_at IS NULL;

-- name: RevokeUserEmailVerifications :exec
UPDATE email_verification_tokens SET used_at = now()
WHERE user_id = @user_id AND used_at IS NULL;

-- name: TombstoneUser :execrows
-- Deletes an account without deleting its row (ADR-062): vaults, secrets,
-- versions and share links keep pointing at it. What identifies the person
-- or lets anyone sign in as them is erased; "Deleted user" is what everyone
-- else sees from now on.
UPDATE users
SET deleted_at = now(),
    updated_at = now(),
    email = '',
    full_name = 'Deleted user',
    password_hash = NULL,
    avatar_url = NULL,
    email_verified_at = NULL,
    totp_secret_enc = NULL,
    totp_pending_secret_enc = NULL,
    totp_last_step = NULL,
    totp_enabled = FALSE,
    email_otp_enabled = FALSE,
    email_otp_attempts = 0,
    email_otp_locked_until = NULL,
    passkeys_enabled = FALSE
WHERE id = @id
  AND deleted_at IS NULL;
