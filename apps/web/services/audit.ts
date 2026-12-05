import { apiClient } from "./api-client";
import type { ApiResponse, AuditActor, AuditEntry, CursorMeta } from "@/types";

export interface AuditFilters {
  actorId?: string | undefined;
  action?: string | undefined;
  resourceType?: string | undefined;
  /** ISO timestamps; `to` is exclusive. */
  from?: string | undefined;
  to?: string | undefined;
}

const params = (f: AuditFilters) => ({
  actor_id: f.actorId || undefined,
  action: f.action || undefined,
  resource_type: f.resourceType || undefined,
  from: f.from || undefined,
  to: f.to || undefined,
});

/** The append-only audit log (workspace-scoped). */
export const auditService = {
  async list(
    filters: AuditFilters,
    cursor?: string,
  ): Promise<{ entries: AuditEntry[]; meta: CursorMeta }> {
    const response = await apiClient.get<ApiResponse<AuditEntry[]> & { meta: CursorMeta }>(
      "/audit-logs",
      { params: { ...params(filters), cursor: cursor || undefined, limit: 50 } },
    );
    return { entries: response.data.data ?? [], meta: response.data.meta };
  },

  async actors(): Promise<AuditActor[]> {
    const response = await apiClient.get<ApiResponse<AuditActor[]>>("/audit-logs/actors");
    return response.data.data ?? [];
  },

  /** The filtered log as a CSV file (authenticated, so fetched, not linked). */
  async exportCsv(filters: AuditFilters): Promise<Blob> {
    const response = await apiClient.get<Blob>("/audit-logs/export", {
      params: params(filters),
      responseType: "blob",
    });
    return response.data;
  },
};
