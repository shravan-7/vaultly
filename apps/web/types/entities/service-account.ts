/**
 * A service account (Slice 8.1, API ADR-065): a workspace's non-person
 * member for scripts and CI. It is a member (reveal and write) or a reader
 * (reveal only), in the vaults it is granted.
 */
export type ServiceAccountRole = "member" | "reader";

export interface ServiceAccount {
  /** Its user id: the actor in the audit log, and the userId for grants. */
  id: string;
  name: string;
  role: ServiceAccountRole;
  liveTokens: number;
  vaultGrants: number;
  /** When any of its tokens was last used (to the minute). */
  lastUsedAt: string | null;
  createdByName: string;
  createdAt: string;
}

/** One of its tokens, never the value. */
export interface ServiceToken {
  id: string;
  name: string;
  /** Its first characters, to tell tokens apart. */
  prefix: string;
  expiresAt: string | null;
  lastUsedAt: string | null;
  revokedAt: string | null;
  createdByName: string;
  createdAt: string;
}

export interface ServiceAccountDetail extends ServiceAccount {
  tokens: ServiceToken[];
}

/** A new token: the only time its value is returned. */
export interface CreatedServiceToken extends ServiceToken {
  token: string;
}
