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
  /** This and the next three are only in the list, and only for a vault you can open. */
  pinned?: boolean;
  /** How many people can open it; owners and admins only. */
  peopleCount?: number;
  /** Its secrets that have expired, or do within 7 days. */
  expiringCount?: number;
  /** When one of its secrets last changed; absent without any. */
  changedAt?: string;
  /** When it was deleted; only while it's in the trash. */
  deletedAt?: string;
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
  /** The group it came through (ADR-090); null for the person's own. */
  group: { id: string; name: string } | null;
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
 * The badge colors offered when creating a vault: six muted, mid-luminance
 * tones authored for the charcoal-pastel ground. None is green (sage owns
 * green), amber (warning owns it), or red (error owns it) — a vault badge
 * never reads as a state.
 */
export const VAULT_COLORS = [
  { value: "#7d8fb5", label: "Indigo" },
  { value: "#a9a3d6", label: "Lavender" },
  { value: "#c9a2ad", label: "Rose" },
  { value: "#6d8fa3", label: "Steel" },
  { value: "#b08968", label: "Umber" },
  { value: "#8a93a3", label: "Slate" },
] as const;
