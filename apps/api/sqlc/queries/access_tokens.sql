-- name: RevokeAccessToken :exec
-- Denylist one access token by jti. Idempotent: revoking the same token twice
-- (e.g. a repeated logout) is a no-op.
INSERT INTO revoked_access_tokens (jti, user_id, expires_at)
VALUES ($1, $2, $3)
ON CONFLICT (jti) DO NOTHING;

-- name: PurgeExpiredRevokedAccessTokens :exec
-- Drop denylist rows whose token has expired anyway (signature validation
-- rejects it on exp), keeping the table bounded to roughly one access-token TTL.
DELETE FROM revoked_access_tokens
WHERE expires_at < now();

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
)::boolean AS revoked;
