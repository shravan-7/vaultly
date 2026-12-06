DROP TRIGGER IF EXISTS secret_versions_current_is_latest ON secret_versions;
DROP TRIGGER IF EXISTS secrets_current_is_latest ON secrets;
DROP FUNCTION IF EXISTS secrets_current_is_latest();
DROP TRIGGER IF EXISTS secret_versions_immutable ON secret_versions;
DROP FUNCTION IF EXISTS secret_versions_immutable();
