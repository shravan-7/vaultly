-- Passkeys (Slice 12.2, ADR-082).

-- name: ListPasskeys :many
SELECT * FROM user_passkeys WHERE user_id = @user_id ORDER BY created_at, id;

-- name: CreatePasskey :one
-- No row: that credential is registered already.
INSERT INTO user_passkeys (user_id, name, credential_id, public_key, aaguid, transports, sign_count, backup_eligible, backed_up)
VALUES (@user_id, @name, @credential_id, @public_key, @aaguid, @transports, @sign_count, @backup_eligible, @backed_up)
ON CONFLICT (credential_id) DO NOTHING
RETURNING id;

-- name: UsePasskey :exec
UPDATE user_passkeys
SET sign_count = @sign_count, backed_up = @backed_up, last_used_at = now()
WHERE id = @id;

-- name: HoldPasskeys :exec
-- After the password changed: whoever knew the old one may have added one.
UPDATE user_passkeys SET needs_password = true WHERE user_id = @user_id;

-- name: ReleasePasskey :exec
UPDATE user_passkeys SET needs_password = false WHERE id = @id;

-- name: RenamePasskey :execrows
UPDATE user_passkeys SET name = @name WHERE id = @id AND user_id = @user_id;

-- name: DeletePasskey :execrows
DELETE FROM user_passkeys WHERE id = @id AND user_id = @user_id;

-- name: DeleteUserPasskeys :exec
DELETE FROM user_passkeys WHERE user_id = @user_id;

-- name: SyncPasskeysEnabled :one
-- After adding or removing one, with the user's row locked.
UPDATE users
SET passkeys_enabled = EXISTS (SELECT 1 FROM user_passkeys p WHERE p.user_id = users.id),
    updated_at = now()
WHERE users.id = @id
RETURNING passkeys_enabled;
