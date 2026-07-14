/**
 * Pure access-token helpers — no React, no store, no network.
 *
 * These are the most testable pieces of the session module and encode the two
 * decisions that make proactive refresh possible: reading the access token's
 * own expiry (its JWT `exp`), and deciding from that whether a refresh is due.
 */

/**
 * Decode the `exp` claim from a JWT's payload and return it as a `Date`.
 *
 * The signature is NOT verified here — the API verifies the token on every
 * request; the client only needs to know *when* to refresh. A malformed,
 * non-JWT, or exp-less token yields `null`.
 */
export function decodeAccessTokenExp(token: string): Date | null {
  const parts = token.split(".");
  if (parts.length !== 3) return null;

  const payloadSegment = parts[1];
  if (!payloadSegment) return null;

  const json = decodeBase64UrlToJson(payloadSegment);
  if (!json) return null;

  const exp = json.exp;
  if (typeof exp !== "number" || !Number.isFinite(exp)) return null;

  return new Date(exp * 1000);
}

/**
 * Decide whether the access token should be refreshed at `now`.
 *
 * Returns `true` when the token is absent, unreadable, already expired, or
 * within `skewSeconds` of expiring. Callers must still gate on whether the
 * user is authenticated — this function only speaks to token freshness.
 */
export function shouldRefresh(token: string | null, now: number, skewSeconds: number): boolean {
  if (!token) return true;

  const exp = decodeAccessTokenExp(token);
  if (!exp) return true;

  return exp.getTime() - now <= skewSeconds * 1000;
}

/** Base64url-decode a JWT segment and parse it as JSON, or return null on any failure. */
function decodeBase64UrlToJson(segment: string): Record<string, unknown> | null {
  try {
    const base64 = segment.replace(/-/g, "+").replace(/_/g, "/");
    const padded = base64.padEnd(base64.length + ((4 - (base64.length % 4)) % 4), "=");
    const binary = atob(padded);
    const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
    const json = new TextDecoder().decode(bytes);
    const parsed = JSON.parse(json) as unknown;
    if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
      return parsed as Record<string, unknown>;
    }
    return null;
  } catch {
    return null;
  }
}
