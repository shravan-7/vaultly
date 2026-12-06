import type { SecretType } from "./secret";

export type ShareTTL = "1h" | "24h" | "7d";
export type ShareState = "active" | "expired" | "exhausted" | "revoked";

/** A share link as its workspace sees it. The URL is only shown at creation. */
export interface ShareLink {
  id: string;
  secretId: string;
  vaultId: string;
  secretLabel: string;
  versionNumber: number;
  passwordProtected: boolean;
  maxViews: number | null;
  viewCount: number;
  state: ShareState;
  expiresAt: string;
  revokedAt: string | null;
  createdBy: string;
  createdAt: string;
}

/** Returned once by create: the only time the token (and URL) exists. */
export interface CreatedShareLink extends ShareLink {
  token: string;
  path: string;
}

/**
 * What a recipient sees. `fields` only after a reveal. A password-protected
 * link hides even `secretType` and `secretLabel` (null) until it's unlocked.
 */
export interface PublicShare {
  secretType: SecretType | null;
  secretLabel: string | null;
  passwordProtected: boolean;
  expiresAt: string;
  viewsRemaining: number | null;
  fields: Record<string, string> | null;
}

export const SHARE_TTLS: { value: ShareTTL; label: string }[] = [
  { value: "1h", label: "1 hour" },
  { value: "24h", label: "24 hours" },
  { value: "7d", label: "7 days" },
];
