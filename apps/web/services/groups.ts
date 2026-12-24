import { apiClient } from "./api-client";
import type { ApiResponse, Group, GroupDetail } from "@/types";

const at = (id: string, ...rest: string[]) =>
  ["/groups", ...[id, ...rest].map(encodeURIComponent)].join("/");

/** Groups (ADR-090). Workspace-scoped; owners and admins. */
export const groupService = {
  async list(): Promise<Group[]> {
    const response = await apiClient.get<ApiResponse<Group[]>>("/groups");
    return response.data.data ?? [];
  },

  async get(id: string): Promise<GroupDetail> {
    const response = await apiClient.get<ApiResponse<GroupDetail>>(at(id));
    return response.data.data as GroupDetail;
  },

  async create(name: string): Promise<Group> {
    const response = await apiClient.post<ApiResponse<Group>>("/groups", { name });
    return response.data.data as Group;
  },

  async rename(id: string, name: string): Promise<void> {
    await apiClient.patch(at(id), { name });
  },

  async remove(id: string): Promise<void> {
    await apiClient.delete(at(id));
  },

  /** Puts a person or a vault in a group. */
  async add(id: string, kind: "members" | "vaults", itemId: string): Promise<void> {
    await apiClient.put(at(id, kind, itemId));
  },

  async take(id: string, kind: "members" | "vaults", itemId: string): Promise<void> {
    await apiClient.delete(at(id, kind, itemId));
  },
};
