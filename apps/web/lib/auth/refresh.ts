import { REFRESH_SKEW_SECONDS } from "./constants";
import { refreshRequest } from "./service";
import { authStore } from "./store";
import { shouldRefresh } from "./token";

/**
 * Refresh-token rotation makes concurrent refreshes destructive (the second
 * call sees the rotated cookie as reused and 401s). So the single in-flight
 * refresh promise is held at module scope and shared by every concurrent
 * caller — the request interceptor (proactive) and the 401 handler (reactive)
 * both funnel through it.
 */
let inflight: Promise<string> | null = null;

async function performRefresh(): Promise<string> {
  const accessToken = await refreshRequest();
  authStore.getState().setAccessToken(accessToken);
  return accessToken;
}

/** Force a refresh, single-flighted: concurrent callers await the same promise. */
export function refreshAccessToken(): Promise<string> {
  if (!inflight) {
    inflight = performRefresh().finally(() => {
      inflight = null;
    });
  }
  return inflight;
}

/** Refresh only if the current token is missing or within the skew window. */
export async function ensureValidAccessToken(): Promise<string> {
  const { accessToken } = authStore.getState();
  if (accessToken && !shouldRefresh(accessToken, Date.now(), REFRESH_SKEW_SECONDS)) {
    return accessToken;
  }
  return refreshAccessToken();
}

/** Test/inspection hook — exposed so the single-flight can be reset between tests. */
export function __resetRefreshInflight(): void {
  inflight = null;
}
