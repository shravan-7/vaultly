import { describe, expect, it } from "vitest";
import { decodeAccessTokenExp, shouldRefresh } from "./token";

/** Build a (structurally valid) JWT whose payload carries the given claims. */
function makeJwt(payload: Record<string, unknown>): string {
  const header = btoa(JSON.stringify({ alg: "HS256", typ: "JWT" }));
  return `${header}.${btoa(JSON.stringify(payload))}.signature`;
}

const NOW_MS = 1_700_000_000_000;
const NOW_S = NOW_MS / 1000;
const SKEW = 60;

describe("decodeAccessTokenExp", () => {
  it("returns the expiry date for a token with a numeric exp", () => {
    const decoded = decodeAccessTokenExp(makeJwt({ exp: NOW_S + 3600 }));
    expect(decoded).not.toBeNull();
    expect(decoded?.getTime()).toBe((NOW_S + 3600) * 1000);
  });

  it("returns null for a non-JWT string", () => {
    expect(decodeAccessTokenExp("not-a-jwt")).toBeNull();
  });

  it("returns null when there are not exactly three segments", () => {
    expect(decodeAccessTokenExp("only.two")).toBeNull();
    expect(decodeAccessTokenExp("a.b.c.d")).toBeNull();
  });

  it("returns null when the payload is not JSON", () => {
    const token = `${btoa(JSON.stringify({ typ: "JWT" }))}.${btoa("not-json{")}.sig`;
    expect(decodeAccessTokenExp(token)).toBeNull();
  });

  it("returns null when exp is missing", () => {
    expect(decodeAccessTokenExp(makeJwt({ sub: "user-1" }))).toBeNull();
  });

  it("returns null when exp is not a number", () => {
    expect(decodeAccessTokenExp(makeJwt({ exp: "soon" }))).toBeNull();
  });
});

describe("shouldRefresh", () => {
  it("refreshes when there is no token", () => {
    expect(shouldRefresh(null, NOW_MS, SKEW)).toBe(true);
  });

  it("does not refresh a token that is well within skew", () => {
    expect(shouldRefresh(makeJwt({ exp: NOW_S + 3600 }), NOW_MS, SKEW)).toBe(false);
  });

  it("refreshes an expired token", () => {
    expect(shouldRefresh(makeJwt({ exp: NOW_S - 3600 }), NOW_MS, SKEW)).toBe(true);
  });

  it("refreshes a token inside the skew window", () => {
    expect(shouldRefresh(makeJwt({ exp: NOW_S + 30 }), NOW_MS, SKEW)).toBe(true);
  });

  it("treats the skew boundary as refreshable (<=)", () => {
    expect(shouldRefresh(makeJwt({ exp: NOW_S + SKEW }), NOW_MS, SKEW)).toBe(true);
  });

  it("does not refresh a token one second beyond the skew boundary", () => {
    expect(shouldRefresh(makeJwt({ exp: NOW_S + SKEW + 1 }), NOW_MS, SKEW)).toBe(false);
  });

  it("refreshes when the token is unreadable", () => {
    expect(shouldRefresh("garbage", NOW_MS, SKEW)).toBe(true);
  });
});
