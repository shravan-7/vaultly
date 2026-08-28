import { apiClient } from "./api-client";
import type { ApiResponse } from "@/types";

/** Access request row as returned by GET /access-requests. */
export interface AccessRequest {
  id: string;
  vaultId: string;
  vaultName: string;
  requesterId: string;
  requesterEmail: string;
  status: "pending" | "approved" | "rejected" | "expired";
  createdAt: string;
}

export interface AccessRequestListMeta {
  page: number;
  perPage: number;
  total: number;
}

export interface AccessRequestListParams {
  status?: AccessRequest["status"];
  page?: number;
  perPage?: number;
}

/**
 * Access request endpoints. Members see their own submissions; admins and
 * owners see the workspace queue. Requires the X-Workspace-ID header
 * (attached by the workspace interceptor).
 */
export const accessRequestService = {
  async list(
    params: AccessRequestListParams = {},
  ): Promise<ApiResponse<AccessRequest[]> & { meta: AccessRequestListMeta | null }> {
    const response = await apiClient.get<
      ApiResponse<AccessRequest[]> & { meta: AccessRequestListMeta | null }
    >("/access-requests", { params });
    return response.data;
  },
};
