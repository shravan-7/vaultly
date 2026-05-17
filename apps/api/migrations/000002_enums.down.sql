-- Drop enum types (order matters due to dependencies)
DROP TYPE IF EXISTS oauth_provider;
DROP TYPE IF EXISTS access_request_status;
DROP TYPE IF EXISTS environment_tag;
DROP TYPE IF EXISTS secret_status;
DROP TYPE IF EXISTS secret_type;
DROP TYPE IF EXISTS workspace_role;
DROP TYPE IF EXISTS workspace_plan;
DROP TYPE IF EXISTS workspace_type;
DROP TYPE IF EXISTS app_env_type;
