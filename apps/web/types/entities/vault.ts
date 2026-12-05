/**
 * Vault entity - a named group of secrets inside a workspace. `secretCount`
 * counts live secrets.
 */
export interface Vault {
  id: string;
  workspaceId: string;
  name: string;
  description: string;
  color: string;
  secretCount: number;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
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
