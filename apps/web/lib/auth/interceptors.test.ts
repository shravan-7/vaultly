import axios, { AxiosError, type AxiosAdapter, type InternalAxiosRequestConfig } from "axios";
import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("./refresh", () => ({
  ensureValidAccessToken: vi.fn(),
  refreshAccessToken: vi.fn(),
}));

import { __resetInterceptorRegistration, registerAuthInterceptors } from "./interceptors";
import { refreshAccessToken } from "./refresh";
import { authStore } from "./store";

const mockRefresh = vi.mocked(refreshAccessToken);

/** An adapter that answers every request with 401, as the API does for a dead token. */
const unauthorized: AxiosAdapter = (config: InternalAxiosRequestConfig) =>
  Promise.reject(
    new AxiosError("Unauthorized", "ERR_BAD_REQUEST", config, null, {
      status: 401,
      statusText: "Unauthorized",
      data: {},
      headers: {},
      config,
    }),
  );

function clientWithInterceptors() {
  const client = axios.create({ adapter: unauthorized });
  __resetInterceptorRegistration();
  registerAuthInterceptors(client);
  return client;
}

describe("auth interceptors: 401 recovery", () => {
  beforeEach(() => {
    mockRefresh.mockReset();
    authStore.getState().clearSession();
  });

  it("refreshes once on a 401 while the session is live", async () => {
    authStore.getState().setSession("old-token", {
      id: "u1",
      email: "u@example.com",
      fullName: "U",
      emailVerified: true,
    });
    mockRefresh.mockRejectedValue(new Error("refresh failed"));
    const assign = vi.spyOn(window.location, "assign").mockImplementation(() => {});

    await expect(clientWithInterceptors().get("/workspaces")).rejects.toBeInstanceOf(AxiosError);
    expect(mockRefresh).toHaveBeenCalledTimes(1);
    assign.mockRestore();
  });

  // A 401 that survives a successful refresh is the endpoint's answer, not an
  // expired session: retry exactly once, then give up. The retry marker used
  // to be a Symbol, which axios drops when it rebuilds the config, so this
  // looped forever.
  it("retries a request at most once, even when the refresh succeeds", async () => {
    authStore.getState().setSession("old-token", {
      id: "u1",
      email: "u@example.com",
      fullName: "U",
      emailVerified: true,
    });
    mockRefresh.mockResolvedValue("new-token");
    const assign = vi.spyOn(window.location, "assign").mockImplementation(() => {});

    await expect(clientWithInterceptors().get("/workspaces")).rejects.toBeInstanceOf(AxiosError);
    expect(mockRefresh).toHaveBeenCalledTimes(1);
    assign.mockRestore();
  });

  // The public token endpoints answer 401 for a bad emailed token. That says
  // nothing about the session, so it must not refresh.
  it.each(["/auth/verify-email", "/auth/password-reset/confirm"])(
    "does not refresh on a 401 from %s",
    async (path) => {
      authStore.getState().setSession("old-token", {
        id: "u1",
        email: "u@example.com",
        fullName: "U",
        emailVerified: false,
      });
      await expect(clientWithInterceptors().post(path, { token: "bad" })).rejects.toBeInstanceOf(
        AxiosError,
      );
      expect(mockRefresh).not.toHaveBeenCalled();
    },
  );

  // A request that was already in flight when the session ended (its refresh
  // failed and the session was cleared) must not start another refresh. That
  // refresh would carry the same dead cookie and race the redirect to /signin
  // (#56, E2E scenario C).
  it("does not start a refresh once the session has been cleared", async () => {
    await expect(clientWithInterceptors().get("/workspaces")).rejects.toBeInstanceOf(AxiosError);
    expect(mockRefresh).not.toHaveBeenCalled();
  });
});
