import type { AxiosError, AxiosInstance, InternalAxiosRequestConfig } from "axios";
import { queryClient } from "@/lib/query-client";
import { AUTH_PATHS, REFRESH_PATH } from "./constants";
import { ensureValidAccessToken, isSessionOver, refreshAccessToken } from "./refresh";
import { onReverifyError } from "./reverify";
import { isProtectedRoute } from "./routes";
import { goToSignIn } from "./sign-in-page";
import { isSwapRequest, pendingSessionSwap } from "./swap";
import { authStore } from "./store";

/**
 * Axios interceptors that own token attachment and 401 recovery on the shared
 * `apiClient`. Registered once, as the app starts (app/main.tsx): a component's
 * effect would come after its children's first requests.
 */

// A string key, not a Symbol: axios rebuilds the config for a retry with
// mergeConfig, which copies string keys only. A Symbol marker vanished on
// the retry, so a request that kept answering 401 looped refresh → retry
// forever.
const RETRIED = "_vaultlyRetried";

type RetryableConfig = InternalAxiosRequestConfig & { [RETRIED]?: boolean };

function isAuthPath(url: string | undefined): boolean {
  return url !== undefined && AUTH_PATHS.some((path) => path === url);
}

/** Attach a fresh access token before each non-auth request, refreshing proactively if due. */
async function onRequest(config: InternalAxiosRequestConfig): Promise<InternalAxiosRequestConfig> {
  // Never token-refresh or attach for the auth endpoints themselves.
  if (isAuthPath(config.url)) return config;

  const { isAuthenticated } = authStore.getState();
  if (!isAuthenticated) return config;

  try {
    const token = await ensureValidAccessToken();
    config.headers.Authorization = `Bearer ${token}`;
  } catch (err) {
    // No answer, as when the page is being left: this request fails for that
    // reason. Sent without a token it would get a 401 and refresh once more,
    // and the API makes up for only one lost refresh (API ADR-037).
    if (!isSessionOver(err)) throw err;
    // Refused: that 401 already routed to logout, so let this request proceed
    // unauthenticated (it will be moot once the redirect lands).
  }
  return config;
}

/**
 * If a session swap is under way, wait for it: true if it handed this
 * client a new session.
 */
async function swappedIn(config: unknown): Promise<boolean> {
  const swap = pendingSessionSwap();
  // The swap's own request fails like any other: never wait on itself.
  if (!swap || isSwapRequest(config)) return false;
  const before = authStore.getState().accessToken;
  try {
    await swap;
  } catch {
    return false;
  }
  const after = authStore.getState().accessToken;
  return after !== null && after !== before;
}

/**
 * The refresh failed: the session is over, unless a session swap is
 * replacing it. Never waits: the refresh may be the swap's own (its request
 * got a 401 and is refreshing), and the swap would then wait on this. So
 * reject at once, and decide on the redirect when the swap settles.
 */
function redirectUnlessSwappedIn(): void {
  const swap = pendingSessionSwap();
  if (!swap) {
    clearSessionAndRedirect();
    return;
  }
  const before = authStore.getState().accessToken;
  const settle = () => {
    const after = authStore.getState().accessToken;
    if (after === null || after === before) clearSessionAndRedirect();
  };
  swap.then(settle, settle);
}

/**
 * Clear the session and hard-navigate to signin (used on unrecoverable 401s).
 * A page that needs no session stays: on /signin itself, loading it again
 * would drop what's typed and the ?next= to go back to.
 */
function clearSessionAndRedirect(): void {
  authStore.getState().clearSession();
  if (!isProtectedRoute(window.location.pathname)) {
    // What pages of the session left behind; this page's own is in use.
    queryClient.removeQueries({ type: "inactive" });
    return;
  }
  goToSignIn();
}

/**
 * The session's token, if it's newer than the one this request was sent
 * with: another request that found the old one expired has refreshed since,
 * and refreshing again would rotate the session for nothing.
 */
function refreshedSince(config: InternalAxiosRequestConfig): string | null {
  const { accessToken } = authStore.getState();
  const sent = config.headers.Authorization;
  return accessToken && sent && sent !== `Bearer ${accessToken}` ? accessToken : null;
}

/**
 * 401 recovery: refresh-once-and-retry on the same client, terminal logout when
 * the API refuses the refresh. When it couldn't be asked, only this request
 * fails, for that reason; the next one tries again.
 */
async function onResponseError(client: AxiosInstance, error: AxiosError): Promise<unknown> {
  const status = error.response?.status;
  const config = error.config as RetryableConfig | undefined;

  if (status !== 401 || !config) {
    return Promise.reject(error);
  }

  // The refresh endpoint itself 401'd → the refresh token is gone; session is
  // over, unless a session swap is replacing it (see swap.ts).
  if (config.url === REFRESH_PATH) {
    redirectUnlessSwappedIn();
    return Promise.reject(error);
  }

  // Login/register 401s are bad-credential errors for the page to surface, not recover.
  if (isAuthPath(config.url)) {
    return Promise.reject(error);
  }

  // Already retried once after a refresh — never loop.
  if (config[RETRIED]) {
    return Promise.reject(error);
  }

  // The session already ended while this request was in flight (its proactive
  // refresh failed, and onRequest let it proceed unauthenticated). Another
  // refresh would present the same dead cookie and race the redirect to
  // /signin, so just fail.
  if (!authStore.getState().isAuthenticated) {
    return Promise.reject(error);
  }

  config[RETRIED] = true;
  // The session is being replaced (two-factor turned on or off): wait for
  // the new one rather than refresh the old.
  if (await swappedIn(config)) {
    config.headers.Authorization = `Bearer ${authStore.getState().accessToken}`;
    return client.request(config);
  }
  try {
    const token = refreshedSince(config) ?? (await refreshAccessToken());
    config.headers.Authorization = `Bearer ${token}`;
    return client.request(config);
  } catch (err) {
    if (!isSessionOver(err)) return Promise.reject(err as Error);
    clearSessionAndRedirect();
    return Promise.reject(error);
  }
}

let registered = false;

/** Attach the auth interceptors to a client, idempotently. */
export function registerAuthInterceptors(client: AxiosInstance): void {
  if (registered) return;
  registered = true;
  client.interceptors.request.use(onRequest);
  client.interceptors.response.use(undefined, (error: AxiosError) =>
    onResponseError(client, error),
  );
  // After 401 recovery: a sensitive action asks to re-verify, then retries
  // (Slice 4.4).
  client.interceptors.response.use(undefined, (error: AxiosError) =>
    onReverifyError(client, error),
  );
}

/** Test hook: reset the idempotency guard so a fresh registration can occur. */
export function __resetInterceptorRegistration(): void {
  registered = false;
}
