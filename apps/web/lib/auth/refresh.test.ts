import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("./service", () => ({
  loginRequest: vi.fn(),
  logoutRequest: vi.fn(),
  refreshRequest: vi.fn(),
}));

import { refreshRequest } from "./service";
import { ensureValidAccessToken, refreshAccessToken, __resetRefreshInflight } from "./refresh";
import { authStore } from "./store";

const mockRefreshRequest = vi.mocked(refreshRequest);

describe("refresh single-flight", () => {
  beforeEach(() => {
    __resetRefreshInflight();
    authStore.getState().clearSession();
    mockRefreshRequest.mockReset();
  });

  it("coalesces concurrent callers into one refresh request", async () => {
    let resolveRefresh!: (token: string) => void;
    mockRefreshRequest.mockImplementation(
      () =>
        new Promise<string>((resolve) => {
          resolveRefresh = resolve;
        }),
    );

    const a = refreshAccessToken();
    const b = refreshAccessToken();
    const c = refreshAccessToken();

    // Three callers, exactly one network refresh.
    expect(mockRefreshRequest).toHaveBeenCalledTimes(1);

    resolveRefresh("token-abc");
    const [ra, rb, rc] = await Promise.all([a, b, c]);

    expect(ra).toBe("token-abc");
    expect(rb).toBe("token-abc");
    expect(rc).toBe("token-abc");
    expect(authStore.getState().accessToken).toBe("token-abc");
  });

  it("starts a fresh refresh only after the previous one settles", async () => {
    mockRefreshRequest.mockResolvedValue("first");
    await refreshAccessToken();
    expect(mockRefreshRequest).toHaveBeenCalledTimes(1);

    mockRefreshRequest.mockResolvedValue("second");
    const token = await refreshAccessToken();
    expect(token).toBe("second");
    expect(mockRefreshRequest).toHaveBeenCalledTimes(2);
  });

  it("clears the in-flight slot on rejection so the next caller can retry", async () => {
    mockRefreshRequest.mockRejectedValueOnce(new Error("network"));
    await expect(refreshAccessToken()).rejects.toThrow("network");

    mockRefreshRequest.mockResolvedValue("recovered");
    const token = await refreshAccessToken();
    expect(token).toBe("recovered");
  });

  it("ensureValidAccessToken refreshes when there is no token", async () => {
    mockRefreshRequest.mockResolvedValue("fresh-token");
    const token = await ensureValidAccessToken();
    expect(token).toBe("fresh-token");
    expect(authStore.getState().accessToken).toBe("fresh-token");
  });

  it("ensureValidAccessToken skips refresh when the token is well within skew", async () => {
    // exp 1 hour out >> 60s skew → no refresh.
    const exp = Math.floor(Date.now() / 1000) + 3600;
    const header = btoa(JSON.stringify({ alg: "HS256", typ: "JWT" }));
    const farToken = `${header}.${btoa(JSON.stringify({ exp }))}.sig`;
    authStore.getState().setAccessToken(farToken);

    const token = await ensureValidAccessToken();
    expect(token).toBe(farToken);
    expect(mockRefreshRequest).not.toHaveBeenCalled();
  });
});

describe("refresh when another tab won the race", () => {
  const superseded = { response: { status: 409, data: { error: { code: "refresh_superseded" } } } };

  beforeEach(() => {
    __resetRefreshInflight();
    authStore.getState().clearSession();
    mockRefreshRequest.mockReset();
    vi.useFakeTimers();
  });

  it("retries a superseded refresh until the new cookie works", async () => {
    mockRefreshRequest.mockRejectedValueOnce(superseded).mockResolvedValueOnce("token-after-retry");
    const pending = refreshAccessToken();
    await vi.advanceTimersByTimeAsync(1000);
    await expect(pending).resolves.toBe("token-after-retry");
    expect(mockRefreshRequest).toHaveBeenCalledTimes(2);
    vi.useRealTimers();
  });

  it("gives up after the grace window, so a stale cookie still ends the session", async () => {
    mockRefreshRequest.mockRejectedValue(superseded);
    const pending = refreshAccessToken();
    const settled = expect(pending).rejects.toBe(superseded);
    await vi.advanceTimersByTimeAsync(13_000);
    await settled;
    expect(mockRefreshRequest).toHaveBeenCalledTimes(13);
    vi.useRealTimers();
  });

  it("doesn't retry other failures", async () => {
    const unauthorized = { response: { status: 401, data: { error: { code: "invalid_auth" } } } };
    mockRefreshRequest.mockRejectedValue(unauthorized);
    await expect(refreshAccessToken()).rejects.toBe(unauthorized);
    expect(mockRefreshRequest).toHaveBeenCalledTimes(1);
    vi.useRealTimers();
  });
});
