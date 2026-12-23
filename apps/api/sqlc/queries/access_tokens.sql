-- name: RevokeAccessToken :exec
-- Denylist one access token by jti. Idempotent: revoking the same token twice
-- (e.g. a repeated logout) is a no-op.
INSERT INTO revoked_access_tokens (jti, user_id, expires_at)
VALUES ($1, $2, $3)
ON CONFLICT (jti) DO NOTHING;

-- name: SetUserAccessTokensRevokedAt :exec
-- Revoke every access token issued to the user at or before the cutoff.
-- GREATEST keeps the cutoff monotonic, so an out-of-order write can never
-- re-validate tokens an earlier revocation killed.
UPDATE users
SET access_tokens_revoked_at = GREATEST(COALESCE(access_tokens_revoked_at, sqlc.arg(revoked_at)::timestamptz), sqlc.arg(revoked_at)::timestamptz),
    updated_at = now()
WHERE id = sqlc.arg(user_id);

-- name: IsAccessTokenRevoked :one
-- The per-request check: a token is revoked if its jti is denylisted, or if it
-- was issued at or before the user's cutoff. issued_at is the token's iat,
-- which JWTs carry at second precision, so a token minted in the same second as
-- the cutoff is treated as revoked (fail closed). See ADR-024.
SELECT (
    EXISTS (SELECT 1 FROM revoked_access_tokens r WHERE r.jti = sqlc.arg(jti))
    OR EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = sqlc.arg(user_id)
          AND u.access_tokens_revoked_at IS NOT NULL
          AND u.access_tokens_revoked_at >= sqlc.arg(issued_at)::timestamptz
    )
    -- Or the account is disabled (Slice 9.3): refused at once, whenever
    -- the token was issued.
    OR EXISTS (
        SELECT 1 FROM users u
        WHERE u.id = sqlc.arg(user_id)
          AND u.disabled_at IS NOT NULL
    )
    -- Or its session was signed out (Slice 7.3): the token's rti names the
    -- refresh token it was minted with, and signing out marks every row
    -- of the family. Or all sessions were ended after that refresh token was
    -- made and before this token was: a refresh token revoked other than by
    -- rotation is over, and so is what was minted with it.
    OR EXISTS (
        SELECT 1 FROM refresh_tokens t
        WHERE t.id = sqlc.narg(refresh_token_id)::uuid
          AND (t.signed_out_at IS NOT NULL OR (t.revoked_at IS NOT NULL AND t.rotated_at IS NULL))
    )
)::boolean AS revoked;
