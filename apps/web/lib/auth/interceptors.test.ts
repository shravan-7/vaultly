import axios, { AxiosError, type AxiosAdapter, type InternalAxiosRequestConfig } from "axios";
import type * as Refresh from "./refresh";
import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("./refresh", async (importOriginal) => ({
  isSessionOver: (await importOriginal<typeof Refresh>()).isSessionOver,
  ensureValidAccessToken: vi.fn(),
  refreshAccessToken: vi.fn(),
}));

import { __resetInterceptorRegistration, registerAuthInterceptors } from "./interceptors";
import { ensureValidAccessToken, refreshAccessToken } from "./refresh";
import { authStore } from "./store";
import { swapSession } from "./swap";

const mockRefresh = vi.mocked(refreshAccessToken);

beforeEach(() => window.history.replaceState(null, "", "/vaults"));

/** The API's answer to a refresh whose session is over. */
const refused = new AxiosError("no", "ERR_BAD_REQUEST", undefined, null, { status: 401 } as never);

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
    // As in the app: requests carry the store's current token.
    vi.mocked(ensureValidAccessToken).mockImplementation(
      async () => authStore.getState().accessToken ?? "",
    );
  });

  it("refreshes once on a 401 while the session is live", async () => {
    authStore.getState().setSession("old-token", {
      id: "u1",
      email: "u@example.com",
      fullName: "U",
      emailVerified: true,
    });
    mockRefresh.mockRejectedValue(refused);
    const assign = vi.spyOn(window.location, "assign").mockImplementation(() => {});

    await expect(clientWithInterceptors().get("/workspaces")).rejects.toBeInstanceOf(AxiosError);
    expect(mockRefresh).toHaveBeenCalledTimes(1);
    assign.mockRestore();
  });

  // Leaving a page cuts its requests off, and an API being upgraded is away for
  // a moment. Neither ends the session.
  it.each([
    ["was cut off", undefined, false],
    ["met an error of the API's own", 503, false],
    ["was refused", 401, true],
    ["was refused to a disabled account", 403, true],
  ])("when the refresh %s", async (_, status, signsOut) => {
    authStore.getState().setSession("old-token", {
      id: "u1",
      email: "u@example.com",
      fullName: "U",
      emailVerified: true,
    });
    const response = status && { status, statusText: "", data: {}, headers: {}, config: {} };
    const failure = new AxiosError("no", "ERR_NETWORK", undefined, null, response as never);
    mockRefresh.mockRejectedValue(failure);
    const assign = vi.spyOn(window.location, "assign").mockImplementation(() => {});

    const failed = await clientWithInterceptors()
      .get("/workspaces")
      .catch((err: unknown) => err);
    expect(failed === failure).toBe(!signsOut);
    expect(authStore.getState().isAuthenticated).toBe(!signsOut);
    expect(assign).toHaveBeenCalledTimes(signsOut ? 1 : 0);
    assign.mockRestore();
  });

  // Sent without a token, it would get a 401 and refresh again. The API hands a
  // session whose new cookie got lost back only once (API ADR-037), so a page
  // that's being left would use that up, and the next one is signed out.
  it("doesn't send a request whose refresh was cut off", async () => {
    authStore.getState().setSession("old-token", {
      id: "u1",
      email: "u@example.com",
      fullName: "U",
      emailVerified: true,
    });
    const cutOff = new AxiosError("Network Error", "ERR_NETWORK");
    vi.mocked(ensureValidAccessToken).mockRejectedValue(cutOff);
    const send = vi.fn(unauthorized);
    const client = axios.create({ adapter: send });
    __resetInterceptorRegistration();
    registerAuthInterceptors(client);

    await expect(client.get("/workspaces")).rejects.toBe(cutOff);
    expect(send).not.toHaveBeenCalled();
    expect(mockRefresh).not.toHaveBeenCalled();
    expect(authStore.getState().isAuthenticated).toBe(true);
  });

  // A 401 that survives a successful refresh is the endpoint's answer, not an
  // expired session: retry exactly once, then give up. The retry marker used
  // to be a Symbol, which axios drops when it rebuilds the config, so this
  // looped forever.
  it.each(["/signin", "/signup", "/invite"])(
    "stays on %s when the session is over",
    async (path) => {
      window.history.replaceState(null, "", `${path}?next=%2Fsecrets`);
      authStore.getState().setSession("old-token", {
        id: "u1",
        email: "u@example.com",
        fullName: "U",
        emailVerified: true,
      });
      mockRefresh.mockRejectedValue(refused);
      const assign = vi.spyOn(window.location, "assign").mockImplementation(() => {});
      await expect(clientWithInterceptors().get("/instance")).rejects.toBeInstanceOf(AxiosError);
      expect(authStore.getState().isAuthenticated).toBe(false);
      expect(assign).not.toHaveBeenCalled();
      assign.mockRestore();
    },
  );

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

  // Several requests go out with a token that has just expired. One's 401
  // can arrive after another's refresh has already finished: it retries with
  // that token rather than rotate the session again.
  it("retries with the current token when another request already refreshed", async () => {
    const user = { id: "u1", email: "u@example.com", fullName: "U", emailVerified: true };
    authStore.getState().setSession("old-token", user);
    const adapter: AxiosAdapter = (config) => {
      if (config.headers.Authorization === "Bearer new-token") {
        return Promise.resolve({ status: 200, statusText: "OK", data: "ok", headers: {}, config });
      }
      authStore.getState().setAccessToken("new-token"); // the other request's refresh
      return unauthorized(config);
    };
    const client = axios.create({ adapter });
    __resetInterceptorRegistration();
    registerAuthInterceptors(client);

    expect((await client.get("/workspaces")).data).toBe("ok");
    expect(mockRefresh).not.toHaveBeenCalled();
  });
});

describe("auth interceptors: session swaps (two-factor on or off)", () => {
  beforeEach(() => {
    mockRefresh.mockReset();
    authStore.getState().clearSession();
  });

  // Turning two-factor on ends every session; a request in flight then gets
  // a 401. It must wait for the new session, not refresh the revoked one
  // (which signed the user out).
  it("retries a 401 with the session the swap hands back, without refreshing", async () => {
    const user = { id: "u1", email: "u@example.com", fullName: "U", emailVerified: true };
    authStore.getState().setSession("old-token", user);
    const seen: string[] = [];
    const adapter: AxiosAdapter = (config) => {
      const auth = String(config.headers.Authorization ?? "");
      seen.push(auth);
      if (auth === "Bearer new-token") {
        return Promise.resolve({ status: 200, statusText: "OK", data: "ok", headers: {}, config });
      }
      return unauthorized(config);
    };
    const client = axios.create({ adapter });
    __resetInterceptorRegistration();
    registerAuthInterceptors(client);
    const assign = vi.spyOn(window.location, "assign").mockImplementation(() => {});
    // As in the app: requests carry the store's current token.
    vi.mocked(ensureValidAccessToken).mockImplementation(
      async () => authStore.getState().accessToken ?? "",
    );

    let finish = () => {};
    const swapped = swapSession(
      () =>
        new Promise<{ session: { accessToken: string; user: typeof user } }>((resolve) => {
          finish = () => resolve({ session: { accessToken: "new-token", user } as never });
        }),
    );
    const inFlight = client.get("/workspaces");
    await new Promise((resolve) => setTimeout(resolve, 0));
    finish();
    await swapped;

    await expect(inFlight).resolves.toMatchObject({ data: "ok" });
    expect(mockRefresh).not.toHaveBeenCalled();
    expect(assign).not.toHaveBeenCalled();
    expect(authStore.getState().accessToken).toBe("new-token");
    assign.mockRestore();
  });

  // A 401 on the swap's own request (its token expired, or the session was
  // ended elsewhere) takes the normal refresh path; waiting on the swap
  // would wait on itself forever.
  it("doesn't make the swap's own request wait on itself", async () => {
    const user = { id: "u1", email: "u@example.com", fullName: "U", emailVerified: true };
    authStore.getState().setSession("old-token", user);
    vi.mocked(ensureValidAccessToken).mockImplementation(
      async () => authStore.getState().accessToken ?? "",
    );
    mockRefresh.mockRejectedValue(refused);
    const assign = vi.spyOn(window.location, "assign").mockImplementation(() => {});
    const client = clientWithInterceptors();

    await expect(
      swapSession(async (config) => {
        await client.post("/auth/2fa/totp/enable", {}, config);
        return undefined;
      }),
    ).rejects.toBeInstanceOf(AxiosError);
    expect(mockRefresh).toHaveBeenCalledTimes(1);
    assign.mockRestore();
  });

  // A refresh that fails during a swap rejects at once (it may be the swap's
  // own refresh, which the swap is waiting on), and signs out only if the
  // swap brings no new session.
  it("doesn't wait on a swap when the refresh itself is refused", async () => {
    const user = { id: "u1", email: "u@example.com", fullName: "U", emailVerified: true };
    authStore.getState().setSession("old-token", user);
    const assign = vi.spyOn(window.location, "assign").mockImplementation(() => {});
    const client = clientWithInterceptors();

    let fail = () => {};
    const swapped = swapSession(
      () =>
        new Promise<undefined>((_, reject) => {
          fail = () => reject(new Error("swap failed"));
        }),
    );
    await expect(client.post("/auth/refresh")).rejects.toBeInstanceOf(AxiosError);
    expect(assign).not.toHaveBeenCalled();

    fail();
    await expect(swapped).rejects.toThrow("swap failed");
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(assign).toHaveBeenCalledWith("/signin");
    assign.mockRestore();
  });
});
