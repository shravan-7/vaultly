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
      "secret.version_viewed",
      "secret.version_restored",
      "secret.version_labeled",
    ],
  },
  { group: "Vaults", actions: ["vault.created", "vault.updated", "vault.deleted"] },
  {
    group: "Workspace",
    actions: ["workspace.created", "workspace.renamed", "workspace.deleted"],
  },
];

export const AUDIT_RESOURCE_TYPES = ["secret", "vault", "workspace"] as const;
