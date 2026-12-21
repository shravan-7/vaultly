-- Linked sign-in identities (Slice 4.6, ADR-053).

-- name: GetOAuthAccount :one
-- The account an identity signs in to, if its owner is still active.
SELECT oa.*
FROM oauth_accounts oa
JOIN users u ON u.id = oa.user_id AND u.deleted_at IS NULL
WHERE oa.provider = @provider
  AND oa.provider_user_id = @provider_user_id;

-- name: ListOAuthAccounts :many
SELECT * FROM oauth_accounts
WHERE user_id = @user_id
ORDER BY created_at;

-- name: CreateOAuthAccount :one
INSERT INTO oauth_accounts (user_id, provider, provider_user_id, email)
VALUES (@user_id, @provider, @provider_user_id, @email)
RETURNING *;

-- name: DeleteOAuthAccount :execrows
DELETE FROM oauth_accounts
WHERE user_id = @user_id
  AND provider = @provider;

-- name: CreateOAuthUser :one
-- An account made by signing up with a provider: its email is verified
-- (the provider vouched for it) and it has no password.
-- The first live account is the instance's admin, as in CreateUser.
INSERT INTO users (email, full_name, email_verified_at, is_instance_admin)
VALUES (@email, @full_name, now(), NOT EXISTS (SELECT 1 FROM users WHERE deleted_at IS NULL))
RETURNING *;

-- name: LockUserSignIn :one
-- Whether the account has a password, with the row locked so a concurrent
-- unlink can't leave it with no way in.
SELECT (password_hash IS NOT NULL)::boolean AS has_password
FROM users
WHERE id = @id
  AND deleted_at IS NULL
FOR UPDATE;
