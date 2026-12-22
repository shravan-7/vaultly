-- Instance administration (Slice 9.3, ADR-071).
--
-- An instance admin manages accounts (disable, two-factor reset, resend
-- verification, promote) from the app. Being one grants nothing in any
-- workspace: it isn't read by the workspace or vault permission checks.
ALTER TABLE users
    ADD COLUMN is_instance_admin BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN disabled_at       TIMESTAMPTZ,      -- set: can't sign in, and every token is refused
    ADD CONSTRAINT users_admin_is_person CHECK (NOT is_instance_admin OR kind = 'person'),
    ADD CONSTRAINT users_disabled_is_person CHECK (disabled_at IS NULL OR kind = 'person');

-- An instance set up before this release: its first live account is the
-- admin, as it would have been on a new one.
UPDATE users SET is_instance_admin = TRUE
WHERE id = (
    SELECT id FROM users
    WHERE deleted_at IS NULL AND kind = 'person'
    ORDER BY created_at, id
    LIMIT 1
);

-- The app writes the instance audit log (000038) only through this
-- function, never by INSERT. It records an act by a live, enabled
-- instance admin, and takes the actor's label and the target's email from
-- the users table, so the app can't put words in someone's mouth.
CREATE FUNCTION record_instance_admin_action(actor uuid, act text, target uuid, meta jsonb)
RETURNS uuid
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog, public, pg_temp
AS $$
DECLARE
    actor_email text;
    target_email text;
    new_id uuid;
BEGIN
    SELECT u.email INTO actor_email
    FROM public.users u
    WHERE u.id = actor AND u.is_instance_admin AND u.deleted_at IS NULL AND u.disabled_at IS NULL;
    IF actor_email IS NULL THEN
        RAISE EXCEPTION 'record_instance_admin_action: % is not an instance admin', actor
            USING ERRCODE = 'insufficient_privilege';
    END IF;
    IF act IS NULL OR act !~ '^[a-z_]+\.[a-z_]+$' THEN
        RAISE EXCEPTION 'record_instance_admin_action: bad action'
            USING ERRCODE = 'invalid_parameter_value';
    END IF;
    SELECT u.email INTO target_email FROM public.users u WHERE u.id = target;

    INSERT INTO public.instance_audit_logs (actor_label, actor_id, action, target_user_id, target_email, metadata)
    VALUES ('instance admin ' || actor_email, actor, act, target, target_email, coalesce(meta, '{}'::jsonb))
    RETURNING id INTO new_id;
    RETURN new_id;
END;
$$;

REVOKE ALL ON FUNCTION record_instance_admin_action(uuid, text, uuid, jsonb) FROM PUBLIC;

-- Granted here when the app role already exists (an upgrade that doesn't
-- re-run app-role.sql), and by app-role.sql otherwise.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'vaultly_app') THEN
        GRANT EXECUTE ON FUNCTION record_instance_admin_action(uuid, text, uuid, jsonb) TO vaultly_app;
    END IF;
END $$;
