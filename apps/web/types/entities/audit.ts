import type { SecretType } from "./secret";

/** One audit log entry (API_SPEC §13). `actorId` is null for system events. */
export interface AuditEntry {
  id: string;
  actorId: string | null;
  actorEmail: string;
  action: string;
  resourceType: string;
  resourceId: string | null;
  resourceLabel: string;
  ipAddress: string;
  userAgent: string;
  metadata: Record<string, unknown>;
  createdAt: string;
}

export interface CursorMeta {
  nextCursor: string;
  hasMore: boolean;
  limit: number;
}

/** A secret whose value someone has had (GET /audit-logs/actors/{id}/secrets). */
export interface KnownSecret {
  id: string;
  vaultId: string;
  vaultName: string;
  label: string;
  type: SecretType;
  trashed: boolean;
  /** Its whole vault is in the trash, so it has no page. */
  vaultTrashed: boolean;
  /** The last time they opened, wrote or exported it. */
  knownAt: string;
  /** Every secret value in it was first used after that. */
  changed: boolean;
  /** Someone marked it done since: nothing is left to change. */
  markedDone: boolean;
}

export interface AuditActor {
  id: string;
  email: string;
}

/** The recorded actions, grouped for the filter (mirrors the API). */
export const AUDIT_ACTIONS: { group: string; actions: string[] }[] = [
  {
    group: "Secrets",
    actions: [
      "secret.created",
      "secret.updated",
      "secret.viewed",
      "secret.deleted",
      "secret.restored",
      "secret.expired",
      "secret.purged",
      "secret.version_viewed",
      "secret.version_restored",
      "secret.version_labeled",
      "secret.versions_compared",
      "secret.expiry_warned",
      "secret.expiry_extended",
      "secret.marked_changed",
      "secret.rotation_due",
      "secret.health_checked",
      "secret.moved",
      "secret.copied",
    ],
  },
  {
    group: "Share links",
    actions: [
      "secret_request.created",
      "secret_request.answered",
      "secret_request.withdrawn",
      "share_link.created",
      "share_link.viewed",
      "share_link.revoked",
      "share_link.unlocked",
      "share_link.unlock_failed",
    ],
  },
  {
    group: "Vaults",
    actions: [
      "vault.created",
      "vault.updated",
      "vault.deleted",
      "vault.restored",
      "vault.purged",
      "vault.exported",
      "vault.export_built",
      "vault.imported",
    ],
  },
  {
    group: "Vault access",
    actions: [
      "vault.access_granted",
      "vault.access_changed",
      "vault.access_revoked",
      "vault.access_expired",
      "vault.access_exported",
    ],
  },
  {
    group: "Access requests",
    actions: ["access.requested", "access.approved", "access.rejected", "access.withdrawn"],
  },
  {
    group: "Workspace",
    actions: [
      "workspace.created",
      "workspace.renamed",
      "workspace.deleted",
      "workspace.restored",
      "workspace.ownership_transferred",
      "workspace.ip_allowlist_changed",
    ],
  },
  {
    group: "Members",
    actions: [
      "member.invited",
      "member.invite_resent",
      "member.invite_canceled",
      "member.joined",
      "member.role_changed",
      "member.removed",
      "member.left",
    ],
  },
  {
    group: "Groups",
    actions: [
      "group.created",
      "group.renamed",
      "group.member_added",
      "group.member_removed",
      "group.vault_added",
      "group.vault_removed",
      "group.deleted",
    ],
  },
  {
    group: "Service accounts",
    actions: [
      "service_account.created",
      "service_account.renamed",
      "service_account.role_changed",
      "service_account.deleted",
      "service_account.token_created",
      "service_account.token_revoked",
    ],
  },
  {
    group: "Webhooks",
    actions: [
      "webhook.created",
      "webhook.updated",
      "webhook.deleted",
      "webhook.secret_rotated",
      "webhook.disabled",
    ],
  },
];

export const AUDIT_RESOURCE_TYPES = [
  "secret",
  "secret_request",
  "share_link",
  "vault",
  "workspace",
  "invite",
  "member",
  "access_request",
  "vault_access",
  "group",
  "service_account",
  "webhook",
] as const;
