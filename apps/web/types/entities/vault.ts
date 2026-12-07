import type { Member } from "./workspace";

/**
 * What the caller may do with a vault (Slice 3.1, API ADR-044). `full`: an
 * owner or admin, who opens every vault. `granted`: a member or viewer with
 * a live grant. `none`: listed by name only; its contents stay hidden.
 */
export type VaultAccessLevel = "full" | "granted" | "none";

/**
 * Vault entity - a named group of secrets inside a workspace. `secretCount`
 * counts live secrets, and is absent from a vault the caller can't open.
 * `accessExpiresAt` is when the caller's grant ends (absent when permanent).
 */
export interface Vault {
  id: string;
  workspaceId: string;
  name: string;
  description: string;
  color: string;
  secretCount?: number;
  access: VaultAccessLevel;
  accessExpiresAt?: string;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
}

/** One live grant to a vault (GET /vaults/{id}/access). */
export interface VaultGrant {
  userId: string;
  email: string;
  fullName: string;
  avatarUrl: string | null;
  role: "member" | "viewer";
  expiresAt: string | null;
  grantedBy: string;
  grantedByEmail: string;
  grantedAt: string;
}

/** Who can open a vault: the owner and admins, and the live grants. */
export interface VaultAccessList {
  fullAccess: Member[];
  grants: VaultGrant[];
}

/** Offset-pagination meta (API_SPEC §1). */
export interface PageMeta {
  page: number;
  perPage: number;
  total: number;
}

/** Vault field rules, mirrored from the API. */
export const VAULT_NAME_MAX = 64;
export const VAULT_DESCRIPTION_MAX = 500;

/**
 * The badge colors offered when creating a vault. Mid-chroma so they read on
 * the ink ground without competing with the seal indigo or the stamp red.
 */
export const VAULT_COLORS = [
  { value: "#6366f1", label: "Indigo" },
  { value: "#0ea5e9", label: "Sky" },
  { value: "#14b8a6", label: "Teal" },
  { value: "#22c55e", label: "Green" },
  { value: "#eab308", label: "Amber" },
  { value: "#f97316", label: "Orange" },
  { value: "#ec4899", label: "Pink" },
  { value: "#a855f7", label: "Violet" },
  { value: "#64748b", label: "Slate" },
] as const;
