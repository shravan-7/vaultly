import { apiClient } from "./api-client";
import type { ApiResponse, PageMeta, Vault } from "@/types";

export interface VaultInput {
  name: string;
  description?: string;
  color?: string;
}

export interface VaultListParams {
  search?: string;
  page?: number;
  perPage?: number;
}

/**
 * Vault endpoints. Workspace-scoped: the workspace interceptor attaches
 * X-Workspace-ID to every call.
 */
export const vaultService = {
  async list(params: VaultListParams = {}): Promise<{ vaults: Vault[]; meta: PageMeta }> {
    const response = await apiClient.get<ApiResponse<Vault[]> & { meta: PageMeta }>("/vaults", {
      params: { ...params, search: params.search || undefined },
    });
    return { vaults: response.data.data ?? [], meta: response.data.meta };
  },

  async get(id: string): Promise<Vault> {
    const response = await apiClient.get<ApiResponse<Vault>>(`/vaults/${id}`);
    return response.data.data as Vault;
  },

  async create(input: VaultInput): Promise<Vault> {
    const response = await apiClient.post<ApiResponse<Vault>>("/vaults", input);
    return response.data.data as Vault;
  },

  async update(id: string, patch: Partial<VaultInput>): Promise<Vault> {
    const response = await apiClient.patch<ApiResponse<Vault>>(`/vaults/${id}`, patch);
    return response.data.data as Vault;
  },

  async remove(id: string): Promise<void> {
    await apiClient.delete(`/vaults/${id}`);
  },
};
