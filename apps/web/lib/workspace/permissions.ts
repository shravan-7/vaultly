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
    "share_secrets",
    "manage_share_links",
    "view_audit",
    "manage_members",
  ],
  member: ["view", "reveal_secrets", "edit_secrets", "share_secrets"],
  viewer: ["view"],
};

/**
 * The roles each role may grant (invite as; API WorkspaceRole.CanAssign).
 * Nobody grants owner: ownership moves only by transfer.
 */
export const ASSIGNABLE_ROLES: Record<WorkspaceRole, readonly WorkspaceRole[]> = {
  owner: ["admin", "member", "viewer"],
  admin: ["member", "viewer"],
  member: [],
  viewer: [],
};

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
