import { apiClient } from "./api-client";
import type { ApiResponse, PageMeta } from "@/types";

export type AccessRequestStatus = "pending" | "approved" | "rejected" | "withdrawn" | "expired";

/** An access request (Slice 3.2, API ADR-045). */
export interface AccessRequest {
  id: string;
  vaultId: string;
  vaultName: string;
  requesterId: string;
  requesterEmail: string;
  requesterName: string;
  message: string;
  status: AccessRequestStatus;
  reviewedBy: string | null;
  reviewerEmail: string;
  reviewedAt: string | null;
  /** The approved grant's end; null when permanent (or not approved). */
  grantExpiresAt: string | null;
  rejectionReason: string;
  createdAt: string;
  updatedAt: string;
}

/** Kept for the sidebar badge's count. */
export type AccessRequestListMeta = PageMeta;

export interface AccessRequestListParams {
  status?: AccessRequestStatus;
  /** Only those approved or rejected, the last decision first. */
  decided?: boolean;
  /** Only the caller's own (owners and admins otherwise see everyone's). */
  mine?: boolean;
  page?: number;
  perPage?: number;
}

/** The longest message or reason the API accepts. */
export const ACCESS_REQUEST_TEXT_MAX = 500;

/**
 * Access request endpoints. Members see their own; owners and admins see the
 * workspace's queue and decide. Workspace-scoped: the interceptor attaches
 * X-Workspace-ID.
 */
export const accessRequestService = {
  async list(
    params: AccessRequestListParams = {},
  ): Promise<ApiResponse<AccessRequest[]> & { meta: AccessRequestListMeta | null }> {
    const response = await apiClient.get<
      ApiResponse<AccessRequest[]> & { meta: AccessRequestListMeta | null }
    >("/access-requests", {
      params: {
        ...params,
        mine: params.mine ? "true" : undefined,
        decided: params.decided ? "true" : undefined,
      },
    });
    return response.data;
  },

  async create(vaultId: string, message: string): Promise<AccessRequest> {
    const response = await apiClient.post<ApiResponse<AccessRequest>>("/access-requests", {
      vaultId,
      message,
    });
    return response.data.data as AccessRequest;
  },

  /** Approve until `expiresAt`, or (null) permanently. */
  async approve(id: string, expiresAt: string | null): Promise<AccessRequest> {
    const response = await apiClient.post<ApiResponse<AccessRequest>>(
      `/access-requests/${id}/approve`,
      { expiresAt },
    );
    return response.data.data as AccessRequest;
  },

  async reject(id: string, reason: string): Promise<AccessRequest> {
    const response = await apiClient.post<ApiResponse<AccessRequest>>(
      `/access-requests/${id}/reject`,
      { reason },
    );
    return response.data.data as AccessRequest;
  },

  async withdraw(id: string): Promise<AccessRequest> {
    const response = await apiClient.post<ApiResponse<AccessRequest>>(
      `/access-requests/${id}/withdraw`,
    );
    return response.data.data as AccessRequest;
  },
};
