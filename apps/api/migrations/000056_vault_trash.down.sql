DROP TRIGGER IF EXISTS secrets_tenancy_fixed ON secrets;
DROP TRIGGER IF EXISTS vaults_tenancy_fixed ON vaults;
DROP FUNCTION IF EXISTS tenancy_fixed();
DROP TRIGGER IF EXISTS workspaces_deleted_time ON workspaces;
DROP TRIGGER IF EXISTS vaults_deleted_time ON vaults;
DROP FUNCTION IF EXISTS deleted_time();
DROP FUNCTION IF EXISTS purge_deleted_vaults(interval, integer);
