import type { CustomField, SecretType } from "./secret";

export type ShareTTL = "1h" | "24h" | "7d";
/** `locked`: too many wrong passwords over the link's life (ADR-055). */
export type ShareState = "active" | "expired" | "exhausted" | "revoked" | "locked";
/** What the share links list can be narrowed to (the API's ?status=). */
export type ShareStatusFilter = ShareState | "all";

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
  /** Who made it, in the list. */
  creatorName?: string;
  creatorEmail?: string;
  createdAt: string;
  lastViewedAt: string | null;
  /** The creator is emailed when the link is opened. */
  notifyOnView: boolean;
  /** Who it's for, in its maker's words; may be empty. They never see it. */
  recipient: string;
}

/** One opening of a link. Address and browser are the creator's alone. */
export interface ShareView {
  id: string;
  viewedAt: string;
  ip: string;
  /** "Firefox on Linux": a short reading of `userAgent`. */
  browser: string;
  userAgent: string;
}

/** A link with its newest views; older ones come by cursor. */
export interface ShareLinkDetail extends ShareLink {
  views: ShareView[];
  nextCursor: string;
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
  /** The sharer's display name and the workspace's name; null until a protected link is unlocked. */
  sharedBy: string | null;
  workspaceName: string | null;
  passwordProtected: boolean;
  expiresAt: string;
  viewsRemaining: number | null;
  fields: Record<string, string> | null;
  customFields: CustomField[] | null;
}

export const SHARE_TTLS: { value: ShareTTL; label: string }[] = [
  { value: "1h", label: "1 hour" },
  { value: "24h", label: "24 hours" },
  { value: "7d", label: "7 days" },
];

/** A secret someone was asked for that hasn't come yet (ADR-092). */
export interface SecretRequest {
  id: string;
  vaultId: string;
  vaultName: string;
  type: SecretType;
  label: string;
  message: string;
  askedBy: string;
  createdAt: string;
  expiresAt: string;
}

/** What someone with the link sees. */
export type PublicSecretRequest = Pick<
  SecretRequest,
  "type" | "label" | "message" | "askedBy" | "expiresAt"
> & { workspaceName: string };
