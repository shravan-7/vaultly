DROP FUNCTION IF EXISTS purge_trashed_secrets(interval, integer);
DROP TRIGGER IF EXISTS secrets_trash_time ON secrets;
DROP FUNCTION IF EXISTS secrets_trash_time();
