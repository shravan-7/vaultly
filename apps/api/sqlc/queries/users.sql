-- name: GetUserByEmail :one
-- People only: a service account's address is never signed in with, reset,
-- linked or invited (Slice 8.1).
SELECT * FROM users
WHERE email = $1
  AND deleted_at IS NULL
  AND kind = 'person'
LIMIT 1;

-- name: GetUserByID :one
SELECT * FROM users
WHERE id = $1
  AND deleted_at IS NULL
LIMIT 1;

-- name: CreateUser :one
-- The instance's first live account is its admin (Slice 9.3, ADR-071).
-- Signups are serialized (LockSignups), so two can't both be first.
INSERT INTO users (email, password_hash, full_name, is_instance_admin)
VALUES ($1, $2, $3, NOT EXISTS (SELECT 1 FROM users WHERE deleted_at IS NULL))
RETURNING *;

-- name: LockUserForSession :one
-- Taken before a session is made or renewed. What ends all of a user's
-- sessions updates this row first, so one waits for the other: a session made
-- just before is ended with the rest, and one made just after sees that
-- sessions were ended. No row: the account is deleted.
SELECT COALESCE(password_hash, '')::text AS password_hash, access_tokens_revoked_at
FROM users
WHERE id = $1 AND deleted_at IS NULL
FOR SHARE;

-- name: CreateRefreshToken :one
-- family_id is the session (ADR-051): new for a sign-in, carried over on
-- rotation, and with it when the session began (Slice 7.3).
-- A disabled account (Slice 9.3) gets no session: no row is inserted, so
-- every way in (password, a provider, two-factor, the CLI, refresh) stops
-- here.
INSERT INTO refresh_tokens (user_id, token_hash, expires_at, ip_address, user_agent, family_id, session_started_at)
SELECT $1, $2, $3, $4, $5, $6,
       COALESCE((SELECT min(f.session_started_at) FROM refresh_tokens f WHERE f.user_id = $1 AND f.family_id = $6), now())
WHERE NOT EXISTS (SELECT 1 FROM users u WHERE u.id = $1 AND u.disabled_at IS NOT NULL)
RETURNING *;

-- Returns the row for a hash REGARDLESS of revoked/expired state. The
-- active-vs-revoked-vs-expired judgement is policy that belongs to
-- RefreshTokenService.Rotate, which needs to SEE revoked rows to detect
-- replay (a reused/revoked token triggers mass-revocation per SECURITY.md).
-- Do NOT re-add the revoked_at/expires_at filters here — doing so silently
-- disables refresh-token reuse detection.
-- name: GetRefreshTokenByHash :one
SELECT * FROM refresh_tokens
WHERE token_hash = $1
LIMIT 1;

-- name: RevokeRefreshToken :one
UPDATE refresh_tokens
SET revoked_at = now()
WHERE id = $1
RETURNING *;

-- name: RotateOutRefreshToken :one
-- Revokes a token because it was just rotated. rotated_at opens the short
-- reuse grace window for concurrent refreshes (ADR-037). Only a live token
-- rotates: re-checked here, under the row lock, because the caller read it
-- before its transaction. No row: another refresh rotated it first, or its
-- owner signed the session out meanwhile (Slice 7.3).
UPDATE refresh_tokens
SET revoked_at = now(), rotated_at = now()
WHERE id = $1
  AND revoked_at IS NULL
  AND signed_out_at IS NULL
RETURNING *;

-- name: RevokeAllUserRefreshTokens :exec
-- Ends every session: live tokens are revoked, and recently rotated ones lose
-- their reuse grace (rotated_at cleared), so after sign-out-everywhere, a
-- password reset or a theft response, no old token is treated as a
-- concurrent refresh. signed_out_at says they're over: a browser that still
-- has one is refused, but it isn't theft, which would end the sessions made
-- since.
UPDATE refresh_tokens
SET revoked_at = COALESCE(revoked_at, now()),
    rotated_at = NULL,
    signed_out_at = COALESCE(signed_out_at, now())
WHERE user_id = $1
  AND (revoked_at IS NULL OR rotated_at IS NOT NULL);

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
-- Conditional, so two requests racing with one token can't both spend it:
-- the loser matches no row (single-use under concurrency).
UPDATE password_resets
SET used_at = now()
WHERE id = $1
  AND used_at IS NULL
  AND expires_at > now()
RETURNING *;

-- name: RevokeAllUserPasswordResetTokens :exec
UPDATE password_resets
SET used_at = now()
WHERE user_id = $1
  AND used_at IS NULL;

-- name: RevokeAllUserEmailVerificationTokens :exec
-- A fresh verification link retires the older ones (ADR-040).
UPDATE email_verification_tokens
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
  AND used_at IS NULL
  AND expires_at > now()
RETURNING *;

-- name: VerifyUserEmail :one
UPDATE users
SET email_verified_at = now(),
    updated_at = now()
WHERE id = $1
  AND deleted_at IS NULL
RETURNING *;
