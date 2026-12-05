-- name: PurgeExpiredRefreshTokens :execrows
-- An expired refresh token can never rotate again, but its row still powers
-- reuse detection: if an attacker stole and rotated it, the real user later
-- presenting it is what ends the attacker's session (ADR-029). So an expired
-- row is only purged when:
--   - its user has no live refresh token left (no session to protect), or
--   - it expired more than 90 days ago (a cap so active users' rotation
--     history can't grow forever; a replay that late goes undetected).
DELETE FROM refresh_tokens r
WHERE r.expires_at < now()
  AND (
    r.expires_at < now() - interval '90 days'
    OR NOT EXISTS (
      SELECT 1 FROM refresh_tokens live
      WHERE live.user_id = r.user_id
        AND live.revoked_at IS NULL
        AND live.expires_at > now()
    )
  );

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
