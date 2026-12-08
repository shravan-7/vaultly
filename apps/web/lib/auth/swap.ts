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

let swap: Promise<unknown> | null = null;

/** The swap under way, if any. */
export function pendingSessionSwap(): Promise<unknown> | null {
  return swap;
}

type Swappable = { session?: LoginResponse["data"] } | undefined;

/**
 * Run a request that replaces the session, and adopt the session it hands
 * back before anything waiting on the swap resumes.
 */
export function swapSession<T extends Swappable>(request: () => Promise<T>): Promise<T> {
  const run = request().then((result) => {
    if (result?.session) {
      authStore.getState().setSession(result.session.accessToken, result.session.user);
    }
    return result;
  });
  const current = run.finally(() => {
    if (swap === current) swap = null;
  });
  swap = current;
  return run;
}
