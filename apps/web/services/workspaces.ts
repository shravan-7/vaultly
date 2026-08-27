import { apiClient } from "./api-client";
import type { ApiResponse, Workspace } from "@/types";

/**
 * Workspace endpoints. All calls are workspace-agnostic (they resolve the
 * user's memberships); the X-Workspace-ID header for workspace-scoped
 * endpoints elsewhere is attached by the workspace interceptor.
 */
export const workspaceService = {
  /** All workspaces the authenticated user is a member of. */
  async list(): Promise<ApiResponse<Workspace[]>> {
    const response = await apiClient.get<ApiResponse<Workspace[]>>("/workspaces");
    return response.data;
  },
};
