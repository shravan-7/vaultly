import { isAxiosError } from "axios";

/**
 * Rate-limit (HTTP 429) helpers. The API answers a request over the limit
 * with 429 `rate_limit_exceeded` and a Retry-After header in seconds
 * (PRD §17, ADR-026, ADR-028); the API exposes the header through CORS so
 * the browser can read it.
 */

/** Whether the error is the API refusing a request over the rate limit. */
export function isRateLimited(error: unknown): boolean {
  return isAxiosError(error) && error.response?.status === 429;
}

/**
 * Seconds to wait before retrying, from Retry-After: delay-seconds or an
 * HTTP date (RFC 9110 §10.2.3). At least 1; null when the header is missing
 * or unreadable.
 */
export function retryAfterSeconds(error: unknown, now: number = Date.now()): number | null {
  if (!isRateLimited(error) || !isAxiosError(error)) return null;
  const raw: unknown = error.response?.headers?.["retry-after"];
  if (typeof raw !== "string" || raw.trim() === "") return null;
  const value = raw.trim();
  if (/^\d+$/.test(value)) return Math.max(1, Number(value));
  // Otherwise only an HTTP date ("Sun, 06 Nov 1994 08:49:37 GMT"): a bare
  // number like "1.5" isn't one, though Date.parse might accept it.
  if (!/^[A-Za-z]{3}, /.test(value)) return null;
  const date = Date.parse(value);
  if (Number.isNaN(date)) return null;
  return Math.max(1, Math.ceil((date - now) / 1000));
}

/** What to tell someone who hit the limit. */
export function rateLimitMessage(seconds: number | null): string {
  if (seconds === null) return "Too many requests. Wait a moment, then try again.";
  if (seconds < 60) {
    return `Too many requests. Try again in ${seconds} second${seconds === 1 ? "" : "s"}.`;
  }
  const minutes = Math.ceil(seconds / 60);
  return `Too many requests. Try again in ${minutes} minute${minutes === 1 ? "" : "s"}.`;
}
