-- Back to owner-only workspaces (ADR-030): workspaces.owner_id was never
-- dropped, so removing the memberships loses no ownership.
DROP TRIGGER IF EXISTS workspace_memberships_owner_is_member ON workspace_memberships;
DROP TRIGGER IF EXISTS workspaces_owner_is_member ON workspaces;
DROP FUNCTION IF EXISTS workspace_owner_is_member();
DROP TRIGGER IF EXISTS workspace_memberships_guard ON workspace_memberships;
DROP FUNCTION IF EXISTS workspace_memberships_guard();
DROP TABLE IF EXISTS workspace_memberships;
