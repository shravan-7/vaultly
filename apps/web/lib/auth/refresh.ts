import { isAxiosError } from "axios";
import { getErrorCode } from "@/lib/api-errors";
import {
  REFRESH_SKEW_SECONDS,
  REFRESH_SUPERSEDED_CODE,
  REFRESH_SUPERSEDED_MAX_RETRIES,
  REFRESH_SUPERSEDED_RETRY_MS,
} from "./constants";
import { refreshRequest } from "./service";
import { authStore } from "./store";
import { shouldRefresh } from "./token";

/**
 * Refresh-token rotation makes concurrent refreshes in one tab wasteful (the
 * second would present the cookie the first just rotated). So the single in-flight
 * refresh promise is held at module scope and shared by every concurrent
 * caller — the request interceptor (proactive) and the 401 handler (reactive)
 * both funnel through it.
 */
let inflight: Promise<string> | null = null;

const wait = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * Single-flight covers one tab; tabs share the cookie. When another tab wins
 * the race, the API says `refresh_superseded` and this one retries with the
 * cookie the winner set (see REFRESH_SUPERSEDED_CODE).
 */
async function refreshWithRetry(): Promise<string> {
  for (let attempt = 0; ; attempt++) {
    try {
      return await refreshRequest();
    } catch (err) {
      if (
        getErrorCode(err) !== REFRESH_SUPERSEDED_CODE ||
        attempt >= REFRESH_SUPERSEDED_MAX_RETRIES
      ) {
        throw err;
      }
      await wait(REFRESH_SUPERSEDED_RETRY_MS);
    }
  }
}

async function performRefresh(): Promise<string> {
  const accessToken = await refreshWithRetry();
  authStore.getState().setAccessToken(accessToken);
  return accessToken;
}

/**
 * Whether a failed refresh means the session is over: the API refused it. No
 * answer, or an error of the API's own, says nothing about the session. The
 * browser cuts a refresh off when the page is left, and an API being upgraded
 * is away for a moment.
 */
export function isSessionOver(err: unknown): boolean {
  const status = isAxiosError(err) ? err.response?.status : undefined;
  return status === 401 || status === 403;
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
