ALTER TABLE workspace_invites
    DROP CONSTRAINT workspace_invites_role_chk,
    ADD CONSTRAINT workspace_invites_role_chk CHECK (role <> 'owner');

-- Service accounts can't outlive their tables: end their memberships and
-- grants, then remove the accounts (their audit entries keep the row).
UPDATE vault_memberships g SET revoked_at = now()
FROM users u WHERE u.id = g.user_id AND u.kind = 'service' AND g.revoked_at IS NULL;
UPDATE workspace_memberships m SET removed_at = now(), role = 'viewer'
FROM users u WHERE u.id = m.user_id AND u.kind = 'service' AND m.removed_at IS NULL;
UPDATE workspace_memberships m SET role = 'viewer'
FROM users u WHERE u.id = m.user_id AND u.kind = 'service' AND m.role = 'reader';
UPDATE users SET deleted_at = COALESCE(deleted_at, now()) WHERE kind = 'service';

DROP TABLE IF EXISTS service_account_tokens;
DROP TABLE IF EXISTS service_accounts;
ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_service_no_password_chk,
    DROP CONSTRAINT IF EXISTS users_kind_chk,
    DROP COLUMN IF EXISTS kind;
