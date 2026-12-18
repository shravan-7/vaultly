"use client";

import { useCallback } from "react";
import type { WorkspaceRole } from "@/types";
import { useCurrentWorkspace } from "./hooks";

/**
 * The permission matrix (Slice 2.4, API ADR-042), mirrored from the API's
 * service.rolePermissions. The API enforces it; the app uses it only to
 * hide what a role can't do. permissions.test.ts checks this table against
 * the API's testdata/permissions.json, so the two can't drift.
 */
export type Permission =
  | "view"
  | "reveal_secrets"
  | "edit_secrets"
  | "trash_secrets"
  | "manage_vaults"
  | "manage_vault_access"
  | "share_secrets"
  | "manage_share_links"
  | "view_audit"
  | "manage_members"
  | "manage_workspace";

export const ROLE_PERMISSIONS: Record<WorkspaceRole, readonly Permission[]> = {
  owner: [
    "view",
    "reveal_secrets",
    "edit_secrets",
    "trash_secrets",
    "manage_vaults",
    "manage_vault_access",
    "share_secrets",
    "manage_share_links",
    "view_audit",
    "manage_members",
    "manage_workspace",
  ],
  admin: [
    "view",
    "reveal_secrets",
    "edit_secrets",
    "trash_secrets",
    "manage_vaults",
    "manage_vault_access",
    "share_secrets",
    "manage_share_links",
    "view_audit",
    "manage_members",
  ],
  member: ["view", "reveal_secrets", "edit_secrets", "share_secrets"],
  viewer: ["view"],
  // Only service accounts hold it (Slice 8.1, API ADR-065).
  reader: ["view", "reveal_secrets"],
};

/**
 * The roles each role may grant (invite as, change someone to; API
 * WorkspaceRole.CanAssign). Nobody grants owner: ownership moves only by
 * transfer.
 */
export const ASSIGNABLE_ROLES: Record<WorkspaceRole, readonly WorkspaceRole[]> = {
  owner: ["admin", "member", "viewer"],
  admin: ["member", "viewer"],
  member: [],
  viewer: [],
  reader: [],
};

/**
 * Whether `caller` may change the role of, or remove, someone whose role is
 * `target` (Slice 2.6; API mayManage): they manage members, and `target` is
 * a role they could grant. The owner manages everyone else; an admin manages
 * members and viewers; nobody manages the owner.
 */
export function canManageMember(
  caller: WorkspaceRole | null | undefined,
  target: WorkspaceRole,
): boolean {
  return !!caller && can(caller, "manage_members") && ASSIGNABLE_ROLES[caller].includes(target);
}

/** Whether `role` may do `permission`. No role (still loading) may do nothing. */
export function can(role: WorkspaceRole | null | undefined, permission: Permission): boolean {
  return !!role && ROLE_PERMISSIONS[role].includes(permission);
}

/**
 * `can` for the current workspace. Until the workspace list loads, every
 * action is hidden rather than flashing in and out.
 */
export function useCan(): (permission: Permission) => boolean {
  const role = useCurrentWorkspace().current?.role;
  // Stable per role, so memoized consumers (the command palette) only
  // recompute when the role changes.
  return useCallback((permission: Permission) => can(role, permission), [role]);
}
