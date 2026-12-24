import { apiClient } from "./api-client";
import type { ApiResponse } from "@/types";

export const trashService = {
  /** For good, all or none. Each has to have been in the trash for a day. */
  async delete(secretIds: string[], vaultIds: string[]): Promise<number> {
    const response = await apiClient.post<ApiResponse<{ deleted: number }>>("/trash/delete", {
      secretIds,
      vaultIds,
    });
    return response.data.data?.deleted ?? 0;
  },
};
