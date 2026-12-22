import type { QueryClient } from "@tanstack/react-query";
import { NOTIFICATIONS_KEY } from "@/lib/notifications/hooks";
import { WORKSPACES_QUERY_KEY, workspaceScopedKey } from "@/lib/workspace/resolve";

/**
 * What to load again for each topic the API names (service/live.go): the
 * first part of the workspace's query keys.
 */
const PARTS: Record<string, string[]> = {
  secrets: ["secrets", "vaults", "tags", "dashboard"],
  vaults: ["vaults", "secrets", "tags", "saved-filters", "dashboard"],
  access: ["vaults", "secrets", "tags", "share-links", "access-requests", "dashboard"],
  "access-requests": ["access-requests", "vaults", "dashboard"],
  "share-links": ["share-links", "dashboard"],
  members: ["members", "invites", "vaults", "dashboard"],
  workspace: ["dashboard"],
  "service-accounts": ["service-accounts", "members", "vaults"],
  webhooks: ["webhooks"],
  audit: ["audit", "audit-actors", "dashboard"],
};

/** Topics that change the list of workspaces, with their names and the caller's role. */
const WORKSPACE_LIST = new Set(["workspace", "members", "access"]);

/** Load again whatever is on screen and may have changed; the rest when it's next shown. */
export function refreshTopics(queryClient: QueryClient, workspaceId: string, topics: string[]) {
  const parts = new Set(topics.flatMap((topic) => PARTS[topic] ?? []));
  void queryClient.invalidateQueries({
    queryKey: workspaceScopedKey(workspaceId),
    predicate: ({ queryKey, state }) =>
      parts.has(String(queryKey[2])) && !(queryKey[2] === "audit" && isReadingBack(state.data)),
  });
  if (topics.some((topic) => WORKSPACE_LIST.has(topic))) {
    void queryClient.invalidateQueries({ queryKey: WORKSPACES_QUERY_KEY });
  }
  if (topics.includes("notifications")) {
    void queryClient.invalidateQueries({ queryKey: NOTIFICATIONS_KEY });
  }
}

/** After a gap in the stream, everything. */
export function refreshAll(queryClient: QueryClient, workspaceId: string) {
  refreshTopics(queryClient, workspaceId, [...Object.keys(PARTS), "notifications"]);
}

/** Someone who loaded older audit entries is reading: new ones on top would move them. */
function isReadingBack(data: unknown): boolean {
  const pages = (data as { pages?: unknown[] } | undefined)?.pages;
  return Array.isArray(pages) && pages.length > 1;
}
