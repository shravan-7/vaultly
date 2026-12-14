import { API_BASE_URL, apiClient } from "./api-client";
import type { ApiResponse, VaultExport, VaultExportFormat, VaultExportLink } from "@/types";

/**
 * Vault export endpoints (Slice 6.6). Workspace-scoped. Asking for one
 * needs recent re-verification: the interceptor prompts for it.
 */
export const exportService = {
  async list(vaultId: string): Promise<VaultExport[]> {
    const response = await apiClient.get<ApiResponse<VaultExport[]>>(`/vaults/${vaultId}/exports`);
    return response.data.data ?? [];
  },

  async create(vaultId: string, format: VaultExportFormat): Promise<VaultExport> {
    const response = await apiClient.post<ApiResponse<VaultExport>>(`/vaults/${vaultId}/exports`, {
      format,
    });
    return response.data.data as VaultExport;
  },

  async link(vaultId: string, exportId: string): Promise<VaultExportLink> {
    const response = await apiClient.post<ApiResponse<VaultExportLink>>(
      `/vaults/${vaultId}/exports/${exportId}/link`,
    );
    return response.data.data as VaultExportLink;
  },
};

/** Where the browser downloads a link from. */
export function exportDownloadUrl(link: VaultExportLink): string {
  return link.url ?? `${API_BASE_URL}${link.path ?? ""}`;
}
