DROP TRIGGER IF EXISTS workspaces_deleted_time ON workspaces;
DROP TRIGGER IF EXISTS vaults_deleted_time ON vaults;
DROP FUNCTION IF EXISTS deleted_time();
DROP FUNCTION IF EXISTS purge_deleted_vaults(interval, integer);
