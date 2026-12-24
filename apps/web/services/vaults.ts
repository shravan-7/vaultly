import { apiClient } from "./api-client";
import type { ApiResponse, PageMeta, Vault, VaultAccessList, VaultGrant } from "@/types";

export interface VaultInput {
  name: string;
  description?: string;
  color?: string;
}

/** With any of them, the caller's pinned vaults come first. */
export type VaultSort = "name" | "created" | "changed" | "expiring";

export interface VaultListParams {
  sort?: VaultSort;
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

  /** Keeps it at the top of the caller's own list, or lets it go. */
  async setPin(id: string, pinned: boolean): Promise<void> {
    await apiClient.request({ method: pinned ? "PUT" : "DELETE", url: `/vaults/${id}/pin` });
  },

  async create(input: VaultInput): Promise<Vault> {
    const response = await apiClient.post<ApiResponse<Vault>>("/vaults", input);
    return response.data.data as Vault;
  },

  async update(id: string, patch: Partial<VaultInput>): Promise<Vault> {
    const response = await apiClient.patch<ApiResponse<Vault>>(`/vaults/${id}`, patch);
    return response.data.data as Vault;
  },

  /** Moves it to the trash, with its secrets. */
  async remove(id: string): Promise<void> {
    await apiClient.delete(`/vaults/${id}`);
  },

  /** The vaults in the trash, last deleted first (owner and admins). */
  async deleted(page: number, perPage: number): Promise<{ vaults: Vault[]; meta: PageMeta }> {
    const response = await apiClient.get<ApiResponse<Vault[]> & { meta: PageMeta }>(
      "/vaults/deleted",
      { params: { page, perPage } },
    );
    return { vaults: response.data.data ?? [], meta: response.data.meta };
  },

  async restore(id: string): Promise<Vault> {
    const response = await apiClient.post<ApiResponse<Vault>>(`/vaults/${id}/restore`);
    return response.data.data as Vault;
  },

  /** Who can open the vault (owners and admins only, Slice 3.1). */
  async access(id: string): Promise<VaultAccessList> {
    const response = await apiClient.get<ApiResponse<VaultAccessList>>(`/vaults/${id}/access`);
    return response.data.data as VaultAccessList;
  },

  /** Grant access, until `expiresAt` or (null) permanently. */
  async grant(id: string, userId: string, expiresAt: string | null): Promise<VaultGrant> {
    const response = await apiClient.post<ApiResponse<VaultGrant>>(`/vaults/${id}/access`, {
      userId,
      expiresAt,
    });
    return response.data.data as VaultGrant;
  },

  /** Extend or shorten a live grant: until `expiresAt`, or (null) permanently (Slice 3.3). */
  async changeAccess(id: string, userId: string, expiresAt: string | null): Promise<VaultGrant> {
    const response = await apiClient.patch<ApiResponse<VaultGrant>>(
      `/vaults/${id}/access/${userId}`,
      { expiresAt },
    );
    return response.data.data as VaultGrant;
  },

  async revoke(id: string, userId: string): Promise<void> {
    await apiClient.delete(`/vaults/${id}/access/${userId}`);
  },
};
