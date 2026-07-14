/**
 * Session module constants.
 *
 * Centralized so the refresh-cookie name and refresh timing policy have a
 * single source of truth shared by the auth module and the server-edge proxy.
 */

/** Name of the HttpOnly refresh-token cookie set by the API. */
export const REFRESH_COOKIE = "vaultly_refresh";

/**
 * Proactive refresh skew, in seconds. The access token is refreshed when its
 * `exp` is within this many seconds of "now", so a request never leaves the
 * client with a token that is about to die. Tunable without code changes.
 */
export const REFRESH_SKEW_SECONDS = 60;

/** API path that exchanges a refresh cookie for a new access token. */
export const REFRESH_PATH = "/auth/refresh";

/** API paths that must NOT trigger token attachment or refresh. */
export const AUTH_PATHS = ["/auth/login", "/auth/register", REFRESH_PATH] as const;
