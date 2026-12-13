/**
 * Secret entity - metadata plus, only when explicitly revealed, decrypted
 * value fields. `fields` is null everywhere else (lists, plain GETs).
 */
export type SecretType = "password" | "api_key" | "env_file" | "ssh_key" | "db_credential";
export type EnvironmentTag = "production" | "staging" | "development" | "other";
export type SecretStatus = "active" | "expired" | "trashed";

export interface Secret {
  id: string;
  vaultId: string;
  workspaceId: string;
  type: SecretType;
  label: string;
  description: string;
  tags: string[];
  environmentTag: EnvironmentTag;
  status: SecretStatus;
  expiresAt: string | null;
  /** Active and expiring within 7 days (Slice 5.3). */
  expiringSoon: boolean;
  currentVersionNumber: number;
  fields: Record<string, string> | null;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
}

/** A secret about to expire, as the dashboard lists it. */
export interface ExpiringSecret {
  id: string;
  vaultId: string;
  vaultName: string;
  type: SecretType;
  label: string;
  expiresAt: string;
}

export const ENVIRONMENT_TAGS: { value: EnvironmentTag; label: string }[] = [
  { value: "production", label: "Production" },
  { value: "staging", label: "Staging" },
  { value: "development", label: "Development" },
  { value: "other", label: "Other" },
];

/** Secret metadata rules, mirrored from the API. */
export const SECRET_LABEL_MAX = 128;
export const SECRET_DESCRIPTION_MAX = 1000;
export const SECRET_MAX_TAGS = 20;
export const TAG_PATTERN = /^[a-z0-9][a-z0-9._-]{0,31}$/;

/** One version in a secret's history. `fields` only when revealed. */
export interface SecretVersion {
  id: string;
  secretId: string;
  versionNumber: number;
  versionLabel: string | null;
  isCurrent: boolean;
  fields: Record<string, string> | null;
  createdBy: string;
  createdByEmail: string;
  createdAt: string;
}

export const VERSION_LABEL_MAX = 64;
