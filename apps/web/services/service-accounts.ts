import { apiClient } from "./api-client";
import type {
  ApiResponse,
  CreatedServiceToken,
  ServiceAccount,
  ServiceAccountDetail,
  ServiceAccountRole,
} from "@/types";

/** Service accounts and their tokens (Slice 8.1). Workspace-scoped. */
export const serviceAccountService = {
  async list(): Promise<ServiceAccount[]> {
    const response =
      await apiClient.get<ApiResponse<{ serviceAccounts: ServiceAccount[] }>>("/service-accounts");
    return response.data.data?.serviceAccounts ?? [];
  },

  async get(id: string): Promise<ServiceAccountDetail> {
    const response = await apiClient.get<ApiResponse<ServiceAccountDetail>>(
      `/service-accounts/${encodeURIComponent(id)}`,
    );
    return response.data.data as ServiceAccountDetail;
  },

  async create(name: string, role: ServiceAccountRole): Promise<ServiceAccount> {
    const response = await apiClient.post<ApiResponse<ServiceAccount>>("/service-accounts", {
      name,
      role,
    });
    return response.data.data as ServiceAccount;
  },

  async update(
    id: string,
    changes: { name?: string; role?: ServiceAccountRole },
  ): Promise<ServiceAccount> {
    const response = await apiClient.patch<ApiResponse<ServiceAccount>>(
      `/service-accounts/${encodeURIComponent(id)}`,
      changes,
    );
    return response.data.data as ServiceAccount;
  },

  async remove(id: string): Promise<void> {
    await apiClient.delete(`/service-accounts/${encodeURIComponent(id)}`);
  },

  /** Needs recent re-verification; the interceptor asks if it's due. */
  async createToken(
    id: string,
    name: string,
    expiresAt: string | null,
  ): Promise<CreatedServiceToken> {
    const response = await apiClient.post<ApiResponse<CreatedServiceToken>>(
      `/service-accounts/${encodeURIComponent(id)}/tokens`,
      { name, expiresAt },
    );
    return response.data.data as CreatedServiceToken;
  },

  async revokeToken(id: string, tokenId: string): Promise<void> {
    await apiClient.delete(
      `/service-accounts/${encodeURIComponent(id)}/tokens/${encodeURIComponent(tokenId)}`,
    );
  },
};
