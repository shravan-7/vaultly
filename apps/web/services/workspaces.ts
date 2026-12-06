import { apiClient } from "./api-client";
import type { ApiResponse, Member, PageMeta, Workspace } from "@/types";

export interface CreateWorkspaceInput {
  name: string;
  /** Optional; the API derives one from the name when omitted. */
  slug?: string;
}

/**
 * Workspace endpoints. These manage workspaces (the id is in the path), so
 * they are workspace-agnostic; the X-Workspace-ID header for workspace-scoped
 * endpoints elsewhere is attached by the workspace interceptor.
 */
export const workspaceService = {
  /** Every workspace the signed-in user is a member of, with their role. */
  async list(): Promise<ApiResponse<Workspace[]>> {
    const response = await apiClient.get<ApiResponse<Workspace[]>>("/workspaces");
    return response.data;
  },

  async get(id: string): Promise<Workspace> {
    const response = await apiClient.get<ApiResponse<Workspace>>(`/workspaces/${id}`);
    return response.data.data as Workspace;
  },

  async create(input: CreateWorkspaceInput): Promise<Workspace> {
    const response = await apiClient.post<ApiResponse<Workspace>>("/workspaces", input);
    return response.data.data as Workspace;
  },

  async rename(id: string, name: string): Promise<Workspace> {
    const response = await apiClient.patch<ApiResponse<Workspace>>(`/workspaces/${id}`, { name });
    return response.data.data as Workspace;
  },

  async remove(id: string): Promise<void> {
    await apiClient.delete(`/workspaces/${id}`);
  },

  /** A page of the workspace's live members, owner first. */
  async members(id: string, perPage = 100): Promise<{ members: Member[]; meta: PageMeta }> {
    const response = await apiClient.get<ApiResponse<Member[]> & { meta: PageMeta }>(
      `/workspaces/${id}/members`,
      { params: { perPage } },
    );
    return { members: response.data.data ?? [], meta: response.data.meta };
  },
};
