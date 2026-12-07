-- Two-factor authentication (Slice 4.2, ADR-049).

-- name: LockTwoFactor :one
-- A user's second-factor state, locked for a change or a check.
SELECT id, email, totp_enabled, totp_secret_enc, totp_pending_secret_enc, totp_last_step
FROM users
WHERE id = @id
  AND deleted_at IS NULL
FOR UPDATE;

-- name: SetPendingTOTPSecret :exec
UPDATE users
SET totp_pending_secret_enc = @secret_enc,
    updated_at = now()
WHERE id = @id;

-- name: EnableTOTP :execrows
-- The confirmed pending secret becomes the secret; the confirming code's
-- step is spent.
UPDATE users
SET totp_secret_enc = totp_pending_secret_enc,
    totp_pending_secret_enc = NULL,
    totp_enabled = true,
    totp_last_step = @step,
    updated_at = now()
WHERE id = @id
  AND totp_pending_secret_enc IS NOT NULL
  AND NOT totp_enabled;

-- name: DisableTOTP :exec
UPDATE users
SET totp_secret_enc = NULL,
    totp_pending_secret_enc = NULL,
    totp_enabled = false,
    totp_last_step = NULL,
    updated_at = now()
WHERE id = @id;

-- name: SpendTOTPStep :execrows
-- Accepts a code's step only if it is later than any accepted before, so
-- a code (or an earlier one) can't be replayed, even by two requests at once.
UPDATE users
SET totp_last_step = @step
WHERE id = @id
  AND totp_enabled
  AND (totp_last_step IS NULL OR totp_last_step < @step);

-- name: DeleteBackupCodes :exec
DELETE FROM user_backup_codes WHERE user_id = @user_id;

-- name: CreateBackupCode :exec
INSERT INTO user_backup_codes (user_id, code_hash) VALUES (@user_id, @code_hash);

-- name: CountBackupCodes :one
SELECT count(*)::int FROM user_backup_codes WHERE user_id = @user_id;

-- name: SpendBackupCode :execrows
-- A backup code works once: spending it deletes it. Codes are 80-bit random
-- values, so a SHA-256 hash looked up directly is enough (ADR-049).
DELETE FROM user_backup_codes WHERE user_id = @user_id AND code_hash = @code_hash;
