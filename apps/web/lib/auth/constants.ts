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

/**
 * When another tab rotates the shared refresh cookie a moment before this one
 * refreshes, the API answers 409 `refresh_superseded` (API ADR-037). By then
 * the browser has, or is about to have, the new cookie, so the refresh is
 * retried after a short wait. The retries outlast the API's 10-second grace
 * window: a cookie that is genuinely stale then gets a definitive 401.
 */
export const REFRESH_SUPERSEDED_CODE = "refresh_superseded";
export const REFRESH_SUPERSEDED_RETRY_MS = 1000;
export const REFRESH_SUPERSEDED_MAX_RETRIES = 12;

/** API path that exchanges a refresh cookie for a new access token. */
export const REFRESH_PATH = "/auth/refresh";

/**
 * API paths that must NOT trigger token attachment or refresh: the session
 * endpoints, and the public token endpoints, whose 401 means the emailed
 * token is bad, not that the session expired.
 */
export const AUTH_PATHS = [
  "/auth/login",
  "/auth/register",
  REFRESH_PATH,
  "/auth/verify-email",
  "/auth/email-verification/request",
  "/auth/password-reset/request",
  "/auth/password-reset/confirm",
  // The second sign-in step (Slice 4.2): a 401 means the challenge expired.
  "/auth/2fa/verify",
  // A code by email for that step (Slice 4.3).
  "/auth/2fa/email/send",
  // Passkeys, alone and for that step (Slice 12.2).
  "/auth/passkeys/signin/begin",
  "/auth/passkeys/signin/finish",
  "/auth/2fa/passkey/begin",
  "/auth/2fa/passkey/verify",
] as const;
