/**
 * The dashboard's counts (Slice 7.5): each is the number the page it links
 * to shows the caller.
 */
export interface DashboardSummary {
  vaults: number;
  secrets: number;
  expiringSoon: number;
  pendingRequests: number;
  /** `queue`: everyone's, waiting on the caller. `mine`: their own. */
  requestsScope: "queue" | "mine";
  /** Null for a role that can't share. */
  activeShareLinks: number | null;
}
