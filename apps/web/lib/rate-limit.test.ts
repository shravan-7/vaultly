import { AxiosError, AxiosHeaders, type InternalAxiosRequestConfig } from "axios";
import { describe, expect, it } from "vitest";
import { getErrorMessage } from "./api-errors";
import { isRateLimited, rateLimitMessage, retryAfterSeconds } from "./rate-limit";

const config = { headers: new AxiosHeaders() } as InternalAxiosRequestConfig;

function httpError(status: number, headers: Record<string, string> = {}, data: unknown = {}) {
  return new AxiosError("fail", String(status), config, null, {
    status,
    statusText: "",
    data,
    headers,
    config,
  });
}

describe("isRateLimited", () => {
  it("is true only for a 429", () => {
    expect(isRateLimited(httpError(429))).toBe(true);
    expect(isRateLimited(httpError(403))).toBe(false);
    expect(isRateLimited(new Error("network"))).toBe(false);
    expect(isRateLimited(undefined)).toBe(false);
  });
});

describe("retryAfterSeconds", () => {
  it("reads delay-seconds", () => {
    expect(retryAfterSeconds(httpError(429, { "retry-after": "42" }))).toBe(42);
  });

  it("is at least one second", () => {
    expect(retryAfterSeconds(httpError(429, { "retry-after": "0" }))).toBe(1);
  });

  it("reads an HTTP date", () => {
    const now = Date.parse("2026-12-14T10:00:00Z");
    const err = httpError(429, { "retry-after": "Mon, 14 Dec 2026 10:01:30 GMT" });
    expect(retryAfterSeconds(err, now)).toBe(90);
  });

  it("is null without a usable header, or for another status", () => {
    expect(retryAfterSeconds(httpError(429))).toBeNull();
    expect(retryAfterSeconds(httpError(429, { "retry-after": "soon" }))).toBeNull();
    expect(retryAfterSeconds(httpError(429, { "retry-after": "1.5" }))).toBeNull();
    expect(retryAfterSeconds(httpError(503, { "retry-after": "5" }))).toBeNull();
  });
});

describe("rateLimitMessage", () => {
  it("says seconds under a minute and minutes beyond", () => {
    expect(rateLimitMessage(1)).toBe("Too many requests. Try again in 1 second.");
    expect(rateLimitMessage(30)).toBe("Too many requests. Try again in 30 seconds.");
    expect(rateLimitMessage(61)).toBe("Too many requests. Try again in 2 minutes.");
    expect(rateLimitMessage(null)).toBe("Too many requests. Wait a moment, then try again.");
  });
});

describe("getErrorMessage", () => {
  it("explains a 429 with the wait instead of the API's generic message", () => {
    const err = httpError(
      429,
      { "retry-after": "12" },
      {
        error: {
          code: "rate_limit_exceeded",
          message: "Too many requests. Please try again later.",
        },
      },
    );
    expect(getErrorMessage(err)).toBe("Too many requests. Try again in 12 seconds.");
  });
});
