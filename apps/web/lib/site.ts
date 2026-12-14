/**
 * Vaultly is AGPL-3.0-only (ADR-056): the app links to its source so anyone
 * using an instance can get it (AGPL §13). An operator running a changed
 * Vaultly points SOURCE_URL at their own source; it's read when the server
 * runs (lib/site-server.ts), so one published image works for any fork.
 */

/** This project's source, when SOURCE_URL isn't set. */
export const DEFAULT_SOURCE_URL = "https://github.com/shravan-7/vaultly";

/** The license the source is distributed under (SPDX identifier). */
export const LICENSE_SPDX = "AGPL-3.0-only";

/**
 * Where to report a vulnerability in Vaultly itself: the project's private
 * advisories (SECURITY.md), whatever fork an instance runs.
 */
export const SECURITY_REPORT_URL = `${DEFAULT_SOURCE_URL}/security/advisories/new`;

/** The license text. */
export const LICENSE_URL = "https://www.gnu.org/licenses/agpl-3.0.html";

/**
 * resolveSourceUrl returns raw when it's an absolute http(s) URL, else the
 * default: a typo must not turn the source link into something else.
 */
export function resolveSourceUrl(raw: string | undefined): string {
  if (!raw) return DEFAULT_SOURCE_URL;
  try {
    const url = new URL(raw.trim());
    if (url.protocol === "https:" || url.protocol === "http:") return url.toString();
  } catch {
    // fall through
  }
  return DEFAULT_SOURCE_URL;
}

/** This instance's public origin, when APP_WEB_URL isn't set. */
export const DEFAULT_WEB_URL = "http://localhost:3000";

/**
 * resolveWebUrl returns the origin of raw when it's an absolute http(s) URL
 * (no trailing slash), else the default. robots.txt and the sitemap use it.
 */
export function resolveWebUrl(raw: string | undefined): string {
  if (!raw) return DEFAULT_WEB_URL;
  try {
    const url = new URL(raw.trim());
    if (url.protocol === "https:" || url.protocol === "http:") return url.origin;
  } catch {
    // fall through
  }
  return DEFAULT_WEB_URL;
}
