import type { SecretFilters } from "@/lib/secrets/filters";
import type { ApiResponse } from "@/types";
import { apiClient } from "./api-client";

/**
 * A named combination of a secret list's filters, private to its owner.
 * `vaultId` is null for workspace search. `filters` is the same shape the
 * list keeps in the URL (Slice 5.5).
 */
export interface SavedFilter {
  id: string;
  vaultId: string | null;
  name: string;
  filters: SecretFilters;
  createdAt: string;
  updatedAt: string;
}

/** The caller's saved filters. */
export const savedFilterService = {
  /** A vault's filters; with no vault, those of workspace search. */
  async list(vaultId: string | null): Promise<SavedFilter[]> {
    const response = await apiClient.get<ApiResponse<SavedFilter[]>>("/saved-filters", {
      params: vaultId ? { vaultId } : {},
    });
    return response.data.data ?? [];
  },

  async create(vaultId: string | null, name: string, filters: SecretFilters): Promise<SavedFilter> {
    const response = await apiClient.post<ApiResponse<SavedFilter>>("/saved-filters", {
      vaultId,
      name,
      filters,
    });
    return response.data.data as SavedFilter;
  },

  async rename(id: string, name: string): Promise<SavedFilter> {
    const response = await apiClient.patch<ApiResponse<SavedFilter>>(`/saved-filters/${id}`, {
      name,
    });
    return response.data.data as SavedFilter;
  },

  async remove(id: string): Promise<void> {
    await apiClient.delete(`/saved-filters/${id}`);
  },
};
