import { z } from "zod";

/**
 * Workspace entity - the tenancy boundary for vaults, secrets, and members.
 * Every user gets a personal workspace at registration; org workspaces are
 * created explicitly. `role` is the caller's role within that workspace.
 */
export interface Workspace {
  id: string;
  name: string;
  slug: string;
  type: "personal" | "org";
  plan: "free" | "pro";
  role: "owner" | "admin" | "member" | "viewer";
  logoUrl: string | null;
  createdAt: string;
}

/** Zod schema for Workspace validation. */
export const workspaceSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  type: z.enum(["personal", "org"]),
  plan: z.enum(["free", "pro"]),
  role: z.enum(["owner", "admin", "member", "viewer"]),
  logoUrl: z.string().nullable(),
  createdAt: z.string(),
});
