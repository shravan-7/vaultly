import { z } from "zod";

/**
 * A role in one workspace, most powerful first (API ADR-041). `reader`
 * (reveal, no write) is held only by service accounts (Slice 8.1, API
 * ADR-065).
 */
export type WorkspaceRole = "owner" | "admin" | "member" | "viewer" | "reader";

/**
 * Workspace entity - the tenancy boundary for vaults, secrets, and members.
 * `role` is the caller's role within that workspace, from their membership.
 * The counts are live vaults and secrets.
 */
export interface Workspace {
  id: string;
  name: string;
  slug: string;
  type: "personal" | "org";
  role: WorkspaceRole;
  ownerId: string;
  logoUrl: string | null;
  vaultCount: number;
  secretCount: number;
  createdAt: string;
  updatedAt: string;
  /** False when its IP allowlist leaves out the caller's address (Slice 12.3). */
  ipAllowed?: boolean;
}

/** Where a workspace may be used from (Slice 12.3). An empty list is anywhere. */
export interface IPAllowlist {
  people: string[];
  serviceAccounts: string[];
  /** The caller's own address, as the server sees it. */
  yourIp: string;
}

/** Zod schema for Workspace validation. */
export const workspaceSchema = z.object({
  id: z.string(),
  name: z.string(),
  slug: z.string(),
  type: z.enum(["personal", "org"]),
  role: z.enum(["owner", "admin", "member", "viewer"]),
  ownerId: z.string(),
  logoUrl: z.string().nullable(),
  vaultCount: z.number(),
  secretCount: z.number(),
  createdAt: z.string(),
  updatedAt: z.string(),
  ipAllowed: z.boolean().optional(),
});

/** Workspace name rules, mirrored from the API (1–64 chars, trimmed). */
export const WORKSPACE_NAME_MAX = 64;

/** A live member of a workspace (GET /workspaces/:id/members). */
export interface Member {
  userId: string;
  email: string;
  fullName: string;
  avatarUrl: string | null;
  role: WorkspaceRole;
  joinedAt: string;
  /** They have a second factor on (Slice 4.5). */
  twoFactorEnabled: boolean;
}

/** A member after a role change: made admin without a second factor, they must turn one on first. */
export interface MemberRoleChanged extends Member {
  twoFactorRequired: boolean;
}

/** An open invitation (GET /workspaces/:id/invites). The token never leaves the email. */
export interface Invite {
  id: string;
  email: string;
  role: WorkspaceRole;
  invitedBy: string;
  inviterName: string;
  expiresAt: string;
  expired: boolean;
  createdAt: string;
}

/** What an invite link offers the signed-in user (POST /invites/inspect). */
export interface InviteView {
  workspaceId: string;
  workspaceName: string;
  inviterName: string;
  role: WorkspaceRole;
  expiresAt: string;
  maskedEmail: string;
  forYou: boolean;
}
