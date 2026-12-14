CREATE TYPE workspace_plan AS ENUM ('free', 'pro');
ALTER TABLE workspaces ADD COLUMN plan workspace_plan NOT NULL DEFAULT 'free';
