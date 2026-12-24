/**
 * Secret entity - metadata plus, only when explicitly revealed, decrypted
 * value fields. `fields` is null everywhere else (lists, plain GETs).
 */
export type SecretType =
  "password" | "api_key" | "env_file" | "ssh_key" | "db_credential" | "secure_note";
export type EnvironmentTag = "production" | "staging" | "development" | "other";
export type SecretStatus = "active" | "expired" | "trashed";

/** How many secrets one bulk change takes. */
export const SECRET_BULK_MAX = 100;

/** One change to several secrets of a vault (POST .../secrets/bulk, ADR-088). */
export interface SecretBulkInput {
  action: "move" | "copy" | "trash" | "restore" | "tag" | "extend";
  secretIds: string[];
  /** For move and copy. */
  toVaultId?: string;
  addTags?: string[];
  removeTags?: string[];
  days?: 30 | 90 | 365;
}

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
  /** How often its values should change, in days (ADR-089); null: no reminder. */
  rotateEveryDays: number | null;
  /** When one of its values was last one it never had before. */
  rotatedAt: string;
  rotationDueAt: string | null;
  /** Active and expiring within 7 days (Slice 5.3). */
  expiringSoon: boolean;
  currentVersionNumber: number;
  fields: Record<string, string> | null;
  /** Fields the user named, in order; null unless revealed (Slice 9.2). */
  customFields: CustomField[] | null;
  createdBy: string;
  createdAt: string;
  updatedAt: string;
  /** When it was deleted; only while it's in the trash. */
  deletedAt?: string;
}

/**
 * A field the user names, on a secret of any type, kept in the same
 * encrypted blob as the type's own fields. Hidden ones are masked until
 * someone asks to see them.
 */
export interface CustomField {
  name: string;
  value: string;
  hidden: boolean;
}

/** Custom field rules, mirrored from the API. */
export const SECRET_MAX_CUSTOM_FIELDS = 20;
export const CUSTOM_FIELD_NAME_MAX = 64;

/** A secret as a shortcut names it (ADR-091). */
export interface SecretAtHand {
  id: string;
  vaultId: string;
  vaultName: string;
  type: SecretType;
  label: string;
}

/** Your favorites, and the secrets you opened last. */
export interface SecretsAtHand {
  favorites: SecretAtHand[];
  recent: SecretAtHand[];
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
  /** The version a restore copied; null for a version made by an edit. */
  restoredFromVersionId: string | null;
  restoredFromVersionNumber: number | null;
  secretId: string;
  versionNumber: number;
  versionLabel: string | null;
  isCurrent: boolean;
  fields: Record<string, string> | null;
  customFields: CustomField[] | null;
  createdBy: string;
  createdByEmail: string;
  createdAt: string;
}

export const VERSION_LABEL_MAX = 64;

/** How one field differs between two versions. */
export type FieldStatus = "added" | "removed" | "changed" | "unchanged";

/** One field of a comparison; `from` and `to` only when values were revealed. */
export interface FieldDiff {
  name: string;
  status: FieldStatus;
  from: string | null;
  to: string | null;
  /** A custom field, compared by name. */
  custom: boolean;
  /** A custom field that's masked. */
  hidden: boolean;
}

export interface VersionComparison {
  from: SecretVersion;
  to: SecretVersion;
  revealed: boolean;
  fields: FieldDiff[];
}

/** What restoring a version would change: field names, never values. */
export interface RestorePreview {
  source: SecretVersion;
  current: SecretVersion;
  changes: { name: string; status: FieldStatus; custom: boolean }[];
}

/** Narrows a version history: a label, and a date range (yyyy-mm-dd). */
export interface VersionFilter {
  q: string;
  from: string;
  to: string;
}

/** A secret with something wrong with its values (GET /secrets/health). */
export type SecretHealth = Secret & {
  vaultName: string;
  overdue: boolean;
  /** Unchanged for a year, without an interval of its own. */
  old: boolean;
  weak: boolean;
  /** Other secrets with one of its values, 20 at most, and how many have it. */
  reusedIn: string[];
  reusedCount: number;
};
