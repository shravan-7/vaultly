import { z } from "zod";

/**
 * Workspace entity - the tenancy boundary for vaults, secrets, and members.
 * `role` is the caller's role within that workspace (always "owner" until
 * memberships land in Milestone 2). The counts are live vaults and secrets.
 */
export interface Workspace {
  id: string;
  name: string;
  slug: string;
  type: "personal" | "org";
  plan: "free" | "pro";
  role: "owner" | "admin" | "member" | "viewer";
  ownerId: string;
  logoUrl: string | null;
  vaultCount: number;
  secretCount: number;
  createdAt: string;
  updatedAt: string;
}

/** Zod schema for Workspace validation. */
export const workspaceSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  type: z.enum(["personal", "org"]),
  plan: z.enum(["free", "pro"]),
  role: z.enum(["owner", "admin", "member", "viewer"]),
  ownerId: z.string(),
  logoUrl: z.string().nullable(),
  vaultCount: z.number(),
  secretCount: z.number(),
  createdAt: z.string(),
  updatedAt: z.string(),
});

/** Workspace name rules, mirrored from the API (1–64 chars, trimmed). */
export const WORKSPACE_NAME_MAX = 64;
