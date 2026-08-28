import type { AxiosInstance } from "axios";
import type { ApiResponse, Workspace } from "@/types";
import { queryClient } from "@/lib/query-client";
import { useWorkspaceStore } from "./store";

export const WORKSPACES_QUERY_KEY = ["workspaces"] as const;

/**
 * The workspace API calls target: the explicit choice if it still names
 * a membership, otherwise the first membership. Read synchronously —
 * the store for the choice, the query cache for memberships.
 */
export function resolveWorkspaceId(): string | null {
  const memberships =
    queryClient.getQueryData<ApiResponse<Workspace[]>>(WORKSPACES_QUERY_KEY)?.data;
  const chosen = useWorkspaceStore.getState().workspaceId;

  if (!memberships || memberships.length === 0) return chosen;
  const match = memberships.find((workspace) => workspace.id === chosen);
  return match?.id ?? memberships[0]?.id ?? chosen;
}

/** The resolved membership object, or null while workspaces are unfetched. */
export function resolveWorkspace(): Workspace | null {
  const id = resolveWorkspaceId();
  const memberships =
    queryClient.getQueryData<ApiResponse<Workspace[]>>(WORKSPACES_QUERY_KEY)?.data;
  return memberships?.find((workspace) => workspace.id === id) ?? null;
}

/**
 * Attach the effective workspace id to every request as X-Workspace-ID.
 * Workspace-scoped endpoints require it; workspace-agnostic endpoints
 * ignore it. Registered once alongside the auth interceptors.
 */
export function registerWorkspaceInterceptor(client: AxiosInstance) {
  client.interceptors.request.use((config) => {
    const workspaceId = resolveWorkspaceId();
    if (workspaceId) config.headers.set?.("X-Workspace-ID", workspaceId);
    return config;
  });
}
