import { isAxiosError, type AxiosInstance } from "axios";
import type { ApiResponse, Workspace } from "@/types";
import { toast } from "@/components/app/toast";
import { queryClient } from "@/lib/query-client";
import { useWorkspaceStore } from "./store";

export const WORKSPACES_QUERY_KEY = ["workspaces"] as const;

/**
 * Query keys for data inside a workspace start with this prefix, so switching
 * or deleting a workspace never serves another workspace's cached rows.
 */
export const workspaceScopedKey = (workspaceId: string | null | undefined, ...parts: unknown[]) =>
  ["ws", workspaceId ?? "none", ...parts] as const;

/** The API's code for "not (or no longer) a member of this workspace". */
const WORKSPACE_ACCESS_DENIED = "workspace_access_denied";

/** The API's code for "a vault in this workspace you can't open" (Slice 3.1). */
const VAULT_ACCESS_DENIED = "vault_access_denied";
const EMAIL_NOT_VERIFIED = "email_not_verified";
/** The workspace can't be used from this address (Slice 12.3). */
const IP_NOT_ALLOWED = "ip_not_allowed";
/** Owners and admins must turn on two-factor first (Slice 4.5). */
const TWO_FACTOR_REQUIRED = "two_factor_required";

/**
 * The membership in effect: the one a link names, else the explicit choice,
 * else the first. Pages and the X-Workspace-ID header both use this, so a
 * page's data is never kept under another workspace's key.
 */
export function pickWorkspace(
  memberships: Workspace[],
  { linkedId, workspaceId }: { linkedId: string | null; workspaceId: string | null },
): Workspace | null {
  const find = (id: string | null) => memberships.find((workspace) => workspace.id === id);
  return find(linkedId) ?? find(workspaceId) ?? memberships[0] ?? null;
}

/**
 * The workspace API calls target: the explicit choice if it still names
 * a membership, otherwise the first membership. Read synchronously —
 * the store for the choice, the query cache for memberships.
 */
export function resolveWorkspaceId(): string | null {
  const memberships =
    queryClient.getQueryData<ApiResponse<Workspace[]>>(WORKSPACES_QUERY_KEY)?.data;
  const state = useWorkspaceStore.getState();
  return pickWorkspace(memberships ?? [], state)?.id ?? state.workspaceId;
}

/**
 * Drop a workspace the user no longer belongs to (removed, or left): out of
 * the switcher, its cached data gone, the choice cleared if it was the
 * current one, so requests fall back to another workspace. Says so once,
 * while the workspace is still in the list.
 */
export function forgetWorkspace(workspaceId: string, { notify = true } = {}) {
  const lost = dropWorkspace(workspaceId);
  void queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY });
  if (notify && lost) sayLost(lost);
}

/** Takes a workspace out of the list and the cache; returns it if it was there. */
function dropWorkspace(workspaceId: string): Workspace | undefined {
  const list = queryClient.getQueryData<ApiResponse<Workspace[]>>(WORKSPACES_QUERY_KEY);
  const lost = list?.data?.find((workspace) => workspace.id === workspaceId);
  if (list?.data && lost) {
    queryClient.setQueryData<ApiResponse<Workspace[]>>(WORKSPACES_QUERY_KEY, {
      ...list,
      data: list.data.filter((workspace) => workspace.id !== workspaceId),
    });
  }
  const store = useWorkspaceStore.getState();
  if (store.workspaceId === workspaceId) store.clearWorkspace();
  queryClient.removeQueries({ queryKey: workspaceScopedKey(workspaceId) });
  return lost;
}

function sayLost(workspace: Workspace) {
  toast.error(`You no longer have access to ${workspace.name}`);
}

/** Workspaces the reader is leaving or deleting: their going is no news. */
const going = new Set<string>();

export function markGoing(workspaceId: string, isGoing: boolean) {
  if (isGoing) going.add(workspaceId);
  else going.delete(workspaceId);
}

/**
 * A newly loaded list can be the first to show that a workspace is gone,
 * before any request about it is refused. Without a word it would just vanish.
 */
export function noticeLost(loaded: Workspace[]) {
  const before = queryClient.getQueryData<ApiResponse<Workspace[]>>(WORKSPACES_QUERY_KEY);
  for (const workspace of before?.data ?? []) {
    if (going.has(workspace.id) || loaded.some((w) => w.id === workspace.id)) continue;
    dropWorkspace(workspace.id);
    sayLost(workspace);
  }
}

/**
 * The workspace a refused request was about. A /workspaces/{id} route is
 * authorized against the id in its path (the X-Workspace-ID header there is
 * just the current workspace, stamped on every request), so the path wins;
 * other routes are about the header's workspace.
 */
export function requestWorkspaceId(config: { url?: string; headers?: unknown }): string | null {
  const match = /^\/?workspaces\/([0-9a-f-]{36})(?:[/?#]|$)/i.exec(config.url ?? "");
  if (match?.[1]) return match[1];
  const headers = config.headers as { get?: (name: string) => unknown } | undefined;
  const header = headers?.get?.("X-Workspace-ID");
  return typeof header === "string" && header ? header : null;
}

/** The lists of vaults, one vault itself, and your own access; the rest is inside a vault. */
function saysWhoOpens([kind, id, ...inside]: readonly unknown[]): boolean {
  if (kind === "detail") return inside.length === 0;
  return kind === "access" ? id === "mine" : ["pages", "list", "all"].includes(kind as string);
}

/**
 * What a 403 about a workspace says of the app's cached data.
 *
 * workspace_access_denied means the user was removed from (or left) that
 * workspace since the list was loaded (Slice 2.6): forget it.
 * vault_access_denied means their access to a vault ended (Slice 3.1):
 * refresh the vaults, so an open vault page re-reads its access and says so
 * instead of failing piecemeal.
 */
export function onWorkspaceRefusal(code: string | undefined, workspaceId: string | null) {
  if (code === WORKSPACE_ACCESS_DENIED) {
    if (workspaceId) forgetWorkspace(workspaceId);
  } else if (code === VAULT_ACCESS_DENIED) {
    const vaults = workspaceScopedKey(workspaceId, "vaults");
    // All of it is out of date, but only what says who can open which vault
    // is asked for again. What's inside a vault would be refused again, and
    // each refusal would start this over, cancelling the answer that ends it.
    void queryClient.invalidateQueries({ queryKey: vaults, refetchType: "none" });
    void queryClient.invalidateQueries({
      queryKey: vaults,
      predicate: ({ queryKey }) => saysWhoOpens(queryKey.slice(vaults.length)),
    });
    for (const part of ["tags", "share-links"]) {
      void queryClient.invalidateQueries({ queryKey: workspaceScopedKey(workspaceId, part) });
    }
    void queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY });
  } else if (code === TWO_FACTOR_REQUIRED) {
    // Re-read the account and roles, so the app shows the two-factor
    // gate (Slice 4.5).
    void queryClient.invalidateQueries({ queryKey: ["me"] });
    void queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY });
  } else if (code === IP_NOT_ALLOWED) {
    // The list says which workspaces this address can use, so the app shows
    // the gate.
    void queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY });
  } else if (code === EMAIL_NOT_VERIFIED) {
    // Workspaces need a verified email (Slice 4.1): re-read the account
    // so the app shows the verification wall.
    void queryClient.invalidateQueries({ queryKey: ["me"] });
  } else if (code === "forbidden") {
    // Still a member, but the role can't do this: it may have just been
    // changed, so refresh the roles the UI decides what to show from.
    void queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY });
  }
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
  client.interceptors.response.use(undefined, (error: unknown) => {
    if (isAxiosError(error) && error.response?.status === 403 && error.config) {
      const code = (error.response.data as { error?: { code?: string } } | undefined)?.error?.code;
      onWorkspaceRefusal(code, requestWorkspaceId(error.config));
    }
    return Promise.reject(error);
  });
}
