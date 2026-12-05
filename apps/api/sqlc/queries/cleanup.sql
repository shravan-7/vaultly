-- name: PurgeExpiredRefreshTokens :execrows
-- Expired refresh tokens can never rotate again (Rotate rejects them), so the
-- rows only cost space. A replay of an already-expired token is rejected as
-- invalid either way.
DELETE FROM refresh_tokens
WHERE expires_at < now();

-- name: PurgeExpiredPasswordResets :execrows
-- Used or not, a reset token past its expiry can't be redeemed.
DELETE FROM password_resets
WHERE expires_at < now();

-- name: PurgeExpiredEmailVerificationTokens :execrows
-- Used or not, a verification token past its expiry can't be redeemed.
DELETE FROM email_verification_tokens
WHERE expires_at < now();

-- name: PurgeExpiredRevokedAccessTokens :execrows
-- Denylist rows whose access token has expired anyway (ADR-024). The worker's
-- scheduled purge replaces the old per-logout purge.
DELETE FROM revoked_access_tokens
WHERE expires_at < now();
