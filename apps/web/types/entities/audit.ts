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
    ],
  },
  {
    group: "Share links",
    actions: [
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
  "share_link",
  "vault",
  "workspace",
  "invite",
  "member",
  "access_request",
  "vault_access",
  "service_account",
  "webhook",
] as const;
