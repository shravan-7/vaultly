-- name: GetUserByEmail :one
SELECT * FROM users
WHERE email = $1
  AND deleted_at IS NULL
LIMIT 1;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1
  AND deleted_at IS NULL
LIMIT 1;

-- name: CreateUser :one
INSERT INTO users (email, password_hash, full_name)
VALUES ($1, $2, $3)
RETURNING *;

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (user_id, token_hash, expires_at, ip_address, user_agent)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetRefreshTokenByHash :one
SELECT * FROM refresh_tokens
WHERE token_hash = $1
  AND revoked_at IS NULL
  AND expires_at > now()
LIMIT 1;

-- name: RevokeRefreshToken :one
UPDATE refresh_tokens
SET revoked_at = now()
WHERE id = $1
RETURNING *;

-- name: RevokeAllUserRefreshTokens :exec
UPDATE refresh_tokens
SET revoked_at = now()
WHERE user_id = $1
  AND revoked_at IS NULL;

-- name: GetRefreshTokenByID :one
SELECT * FROM refresh_tokens
WHERE id = $1
LIMIT 1;

-- name: UpdateUserPassword :one
UPDATE users
SET password_hash = $2,
    updated_at = now()
WHERE id = $1
  AND deleted_at IS NULL
RETURNING *;

-- name: CreatePasswordResetToken :one
INSERT INTO password_resets (user_id, token_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetPasswordResetTokenByHash :one
SELECT * FROM password_resets
WHERE token_hash = $1
  AND used_at IS NULL
  AND expires_at > now()
LIMIT 1;

-- name: MarkPasswordResetTokenUsed :one
UPDATE password_resets
SET used_at = now()
WHERE id = $1
RETURNING *;

-- name: RevokeAllUserPasswordResetTokens :exec
UPDATE password_resets
SET used_at = now()
WHERE user_id = $1
  AND used_at IS NULL;

-- name: CreateEmailVerificationToken :one
INSERT INTO email_verification_tokens (user_id, token_hash, expires_at)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetEmailVerificationTokenByHash :one
SELECT * FROM email_verification_tokens
WHERE token_hash = $1
  AND used_at IS NULL
  AND expires_at > now()
LIMIT 1;

-- name: MarkEmailVerificationTokenUsed :one
UPDATE email_verification_tokens
SET used_at = now()
WHERE id = $1
RETURNING *;

-- name: VerifyUserEmail :one
UPDATE users
SET email_verified_at = now(),
    updated_at = now()
WHERE id = $1
  AND deleted_at IS NULL
RETURNING *;
