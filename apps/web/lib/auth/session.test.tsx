import { beforeEach, describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";

vi.mock("@/services/api-client", () => ({
  apiClient: {
    interceptors: {
      request: { use: vi.fn() },
      response: { use: vi.fn() },
    },
  },
}));

vi.mock("./service", () => ({
  completeGoogleRequest: vi.fn(),
  loginRequest: vi.fn(),
  logoutRequest: vi.fn(),
  logoutAllRequest: vi.fn(),
  refreshRequest: vi.fn(),
}));

import { completeGoogleRequest, loginRequest, logoutAllRequest, logoutRequest } from "./service";
import {
  SessionProvider,
  completeGoogleSignIn,
  logoutEverywhere,
  signOutIdle,
  useSession,
} from "./session";
import { endSessionAt, goToSignIn } from "./sign-in-page";
import { authStore } from "./store";
import type { User } from "@/types";

const mockLoginRequest = vi.mocked(loginRequest);
const mockLogoutRequest = vi.mocked(logoutRequest);
const mockLogoutAllRequest = vi.mocked(logoutAllRequest);

const USER: User = { id: "u1", email: "a@b.c", fullName: "A B", emailVerified: true };

function Probe() {
  const { user, isAuthenticated, login, logout } = useSession();
  return (
    <div>
      <span data-testid="authed">{String(isAuthenticated)}</span>
      <span data-testid="email">{user?.email ?? "none"}</span>
      <button data-testid="login" onClick={() => login({ email: "a@b.c", password: "pw" })}>
        login
      </button>
      <button data-testid="logout" onClick={() => logout()}>
        logout
      </button>
    </div>
  );
}

function renderProbe() {
  return render(
    <SessionProvider>
      <Probe />
    </SessionProvider>,
  );
}

describe("useSession / SessionProvider", () => {
  beforeEach(() => {
    authStore.getState().clearSession();
    mockLoginRequest.mockReset();
    mockLogoutRequest.mockReset();
    mockLogoutAllRequest.mockReset();
    vi.restoreAllMocks();
    vi.spyOn(window.location, "assign").mockImplementation(() => {});
  });

  it("starts unauthenticated with no user", () => {
    renderProbe();
    expect(screen.getByTestId("authed").textContent).toBe("false");
    expect(screen.getByTestId("email").textContent).toBe("none");
  });

  it("login establishes the session and reflects the user", async () => {
    mockLoginRequest.mockResolvedValue({ data: { accessToken: "tok", user: USER } });
    renderProbe();

    fireEvent.click(screen.getByTestId("login"));

    await waitFor(() => expect(screen.getByTestId("authed").textContent).toBe("true"));
    expect(screen.getByTestId("email").textContent).toBe("a@b.c");
    expect(authStore.getState().isAuthenticated).toBe(true);
  });

  it("logout clears the session and calls the logout endpoint", async () => {
    authStore.getState().setSession("tok", USER);
    mockLogoutRequest.mockResolvedValue(undefined);
    renderProbe();
    expect(screen.getByTestId("authed").textContent).toBe("true");

    fireEvent.click(screen.getByTestId("logout"));

    await waitFor(() => expect(screen.getByTestId("authed").textContent).toBe("false"));
    expect(mockLogoutRequest).toHaveBeenCalledTimes(1);
    expect(authStore.getState().isAuthenticated).toBe(false);
  });

  it("logoutEverywhere ends every session, then clears this one and goes to signin", async () => {
    authStore.getState().setSession("tok", USER);
    mockLogoutAllRequest.mockResolvedValue(undefined);

    await logoutEverywhere();

    expect(mockLogoutAllRequest).toHaveBeenCalledTimes(1);
    expect(authStore.getState().isAuthenticated).toBe(false);
    expect(window.location.assign).toHaveBeenCalledWith("/signin");
  });

  // Unlike logout, a failure must not be papered over: the other devices
  // are still signed in, so this one stays signed in too and the caller
  // reports the error.
  it("logoutEverywhere keeps the session and rethrows when the server call fails", async () => {
    authStore.getState().setSession("tok", USER);
    mockLogoutAllRequest.mockRejectedValue(new Error("500"));

    await expect(logoutEverywhere()).rejects.toThrow("500");

    expect(authStore.getState().isAuthenticated).toBe(true);
    expect(window.location.assign).not.toHaveBeenCalled();
  });
});

// Google sign-in (Slice 4.6) ends like a password: a session, or a
// two-factor challenge with no session yet.
describe("completeGoogleSignIn", () => {
  beforeEach(() => authStore.getState().clearSession());

  it("adopts the session", async () => {
    vi.mocked(completeGoogleRequest).mockResolvedValueOnce({
      data: { accessToken: "at", user: USER },
    });
    await expect(completeGoogleSignIn("code")).resolves.toEqual({ signedIn: true });
    expect(completeGoogleRequest).toHaveBeenCalledWith("code");
    expect(authStore.getState().user).toEqual(USER);
  });

  it("hands back a two-factor challenge without a session", async () => {
    vi.mocked(completeGoogleRequest).mockResolvedValueOnce({
      data: { mfaRequired: true, mfaToken: "mfa", methods: ["email"] },
    });
    await expect(completeGoogleSignIn("code")).resolves.toEqual({
      mfaToken: "mfa",
      methods: ["email"],
    });
    expect(authStore.getState().isAuthenticated).toBe(false);
  });

  // A request under way finds the session gone and leaves for sign-in too:
  // it mustn't take the reader somewhere that doesn't say why, or drops
  // where they were.
  it("signing out when idle decides where every redirect goes", async () => {
    authStore.getState().setSession("tok", USER);
    window.history.replaceState(null, "", "/vaults/v1?q=db");
    const idle = "/signin?ended=idle&next=%2Fvaults%2Fv1%3Fq%3Ddb";
    mockLogoutRequest.mockImplementation(async () => goToSignIn());

    await signOutIdle();
    goToSignIn();

    expect(vi.mocked(window.location.assign).mock.calls).toEqual([[idle], [idle], [idle]]);
    endSessionAt("/signin");
  });
});
