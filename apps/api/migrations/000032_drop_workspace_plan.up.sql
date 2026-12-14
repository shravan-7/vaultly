-- Plans are gone (ADR-056): Vaultly is self-hosted and every instance has
-- every feature. Nothing read workspaces.plan beyond echoing it in the API.
ALTER TABLE workspaces DROP COLUMN plan;
DROP TYPE workspace_plan;
