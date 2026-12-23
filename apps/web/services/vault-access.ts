import { FILE_TIMEOUT_MS, apiClient } from "./api-client";
import type { ApiResponse, Member, PageMeta, VaultGrant } from "@/types";

/** A live grant in the access overview (Slice 3.4). */
export interface GrantOverview extends VaultGrant {
  vaultId: string;
  vaultName: string;
  /** The request whose approval made it; null for a direct grant. */
  accessRequestId: string | null;
}

export interface VaultAccessOverview {
  /** The owner and admins, who open every vault. */
  fullAccess: Member[];
  grants: GrantOverview[];
}

export interface MyAccess {
  /** An owner or admin: every vault, no grants needed. */
  fullAccess: boolean;
  grants: GrantOverview[];
}

export interface GrantFilters {
  vaultId?: string | undefined;
  userId?: string | undefined;
  /** "7d": only grants ending within that many days. */
  expiring?: string | undefined;
}

const params = (f: GrantFilters) => ({
  vaultId: f.vaultId || undefined,
  userId: f.userId || undefined,
  expiring: f.expiring || undefined,
});

/** The workspace's vault access (Slice 3.4). Workspace-scoped. */
export const vaultAccessService = {
  /** Owners and admins: every live grant, filtered and paged. */
  async overview(
    filters: GrantFilters,
    page = 1,
    perPage = 50,
  ): Promise<VaultAccessOverview & { meta: PageMeta }> {
    const response = await apiClient.get<ApiResponse<VaultAccessOverview> & { meta: PageMeta }>(
      "/vault-access",
      { params: { ...params(filters), page, perPage } },
    );
    return { ...(response.data.data as VaultAccessOverview), meta: response.data.meta };
  },

  /** What the caller can open. */
  async mine(): Promise<MyAccess> {
    const response = await apiClient.get<ApiResponse<MyAccess>>("/vault-access/mine");
    return response.data.data as MyAccess;
  },

  /** The filtered grants as CSV (authenticated, so fetched, not linked). Audited. */
  async exportCsv(filters: GrantFilters): Promise<Blob> {
    const response = await apiClient.get<Blob>("/vault-access/export", {
      params: params(filters),
      responseType: "blob",
      timeout: FILE_TIMEOUT_MS,
    });
    return response.data;
  },
};
