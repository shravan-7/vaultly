-- The instance audit log (Slice 7.4, ADR-064).

-- name: InsertInstanceAuditLog :exec
INSERT INTO instance_audit_logs (actor_label, actor_id, action, target_user_id, target_email, metadata)
VALUES (@actor_label, sqlc.narg(actor_id), @action, sqlc.narg(target_user_id), sqlc.narg(target_email), @metadata);

-- name: ResetUserTwoFactor :exec
-- Turns off every second factor (Slice 7.4): the authenticator, its
-- pending setup and last step, and email codes with their failure count.
UPDATE users
SET totp_secret_enc = NULL,
    totp_pending_secret_enc = NULL,
    totp_enabled = false,
    totp_last_step = NULL,
    email_otp_enabled = false,
    email_otp_attempts = 0,
    email_otp_locked_until = NULL,
    updated_at = now()
WHERE id = @id
  AND deleted_at IS NULL;
