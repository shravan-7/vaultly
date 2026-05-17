-- Create all custom enum types

CREATE TYPE app_env_type AS ENUM ('development', 'staging', 'production');

CREATE TYPE workspace_type AS ENUM ('personal', 'org');

CREATE TYPE workspace_plan AS ENUM ('free', 'pro');

CREATE TYPE workspace_role AS ENUM ('owner', 'admin', 'member', 'viewer');

CREATE TYPE secret_type AS ENUM (
    'password',
    'api_key',
    'env_file',
    'ssh_key',
    'db_credential'
);

CREATE TYPE secret_status AS ENUM ('active', 'expired', 'trashed');

CREATE TYPE environment_tag AS ENUM ('production', 'staging', 'development', 'other');

CREATE TYPE access_request_status AS ENUM ('pending', 'approved', 'rejected', 'expired');

CREATE TYPE oauth_provider AS ENUM ('google', 'github');
