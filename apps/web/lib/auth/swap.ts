import type { AxiosRequestConfig } from "axios";
import type { LoginResponse } from "@/types";
import { authStore } from "./store";

/**
 * Session swaps. Turning a second factor on or off ends every session and
 * hands this client a new one in the response. A request already in flight
 * when the server ends the old session gets a 401, and refreshing then
 * presents the revoked cookie: without this, that signed the user out (and
 * the redirect aborted the change's own response). While a swap is under
 * way, the 401 handler waits for it and retries with the new session.
 */

let swap: Promise<void> | null = null;

// Marks the swap's own request: a 401 on it must not wait for the swap it
// is part of (it would wait on itself forever). String key: axios keeps only
// string keys on a retried config.
const SWAP_REQUEST = "_vaultlySwapRequest";

/** Whether a request is a session swap's own. */
export function isSwapRequest(config: unknown): boolean {
  return Boolean((config as Record<string, unknown> | undefined)?.[SWAP_REQUEST]);
}

/** The swap under way, if any. */
export function pendingSessionSwap(): Promise<void> | null {
  return swap;
}

type Swappable = { session?: LoginResponse["data"] } | undefined;

/**
 * Run a request that replaces the session, and adopt the session it hands
 * back before anything waiting on the swap resumes.
 */
export function swapSession<T extends Swappable>(
  request: (config: AxiosRequestConfig) => Promise<T>,
): Promise<T> {
  const config = { [SWAP_REQUEST]: true } as AxiosRequestConfig;
  const run = request(config).then((result) => {
    if (result?.session) {
      authStore.getState().setSession(result.session.accessToken, result.session.user);
    }
    return result;
  });
  // What waiters see: it settles when the swap does, and never rejects. A
  // failed swap is told apart by its session not changing (the waiters
  // compare tokens), and a rejection here would go unhandled whenever no
  // request happened to be waiting. The caller still gets run's error.
  const ended = () => {
    if (swap === current) swap = null;
  };
  const current: Promise<void> = run.then(ended, ended);
  swap = current;
  return run;
}
