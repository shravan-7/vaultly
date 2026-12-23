-- Two-factor authentication (Slice 4.2, ADR-049).

-- name: LockTwoFactor :one
-- A user's second-factor state, locked for a change or a check.
SELECT id, email, totp_enabled, totp_secret_enc, totp_pending_secret_enc, totp_last_step,
       email_otp_enabled, email_otp_locked_until, passkeys_enabled, password_hash,
       access_tokens_revoked_at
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

-- name: SetEmailOTPEnabled :exec
-- Email codes on or off (Slice 4.3). Either way the failure count starts
-- afresh.
UPDATE users
SET email_otp_enabled = @enabled,
    email_otp_attempts = 0,
    email_otp_locked_until = NULL,
    updated_at = now()
WHERE id = @id;

-- name: RecordEmailCodeFailure :one
-- A wrong email code (Slice 4.3). The fifth in a row locks email codes for
-- 15 minutes and starts the count again.
UPDATE users
SET email_otp_attempts = CASE WHEN email_otp_attempts + 1 >= @max_failures::int THEN 0 ELSE email_otp_attempts + 1 END,
    email_otp_locked_until = CASE WHEN email_otp_attempts + 1 >= @max_failures::int
                                  THEN now() + make_interval(mins => @lockout_minutes::int)
                                  ELSE email_otp_locked_until END
WHERE id = @id
RETURNING email_otp_locked_until;

-- name: ClearEmailCodeFailures :exec
UPDATE users
SET email_otp_attempts = 0,
    email_otp_locked_until = NULL
WHERE id = @id
  AND (email_otp_attempts <> 0 OR email_otp_locked_until IS NOT NULL);
