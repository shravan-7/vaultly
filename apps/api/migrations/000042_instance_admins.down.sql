DROP FUNCTION IF EXISTS record_instance_admin_action(uuid, text, uuid, jsonb);
ALTER TABLE users
    DROP CONSTRAINT IF EXISTS users_disabled_is_person,
    DROP CONSTRAINT IF EXISTS users_admin_is_person,
    DROP COLUMN IF EXISTS disabled_at,
    DROP COLUMN IF EXISTS is_instance_admin;
