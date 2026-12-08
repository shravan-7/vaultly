import { API_BASE_URL, apiClient } from "./api-client";

/** A sign-in identity linked to the account (Slice 4.6). */
export interface LinkedAccount {
  provider: string;
  email: string;
  linkedAt: string;
}

/** How the account can sign in: its password (if any) and linked accounts. */
export interface SignInMethods {
  hasPassword: boolean;
  accounts: LinkedAccount[];
}

/**
 * Sign in with Google (Slice 4.6, API ADR-053). Signing in is a browser
 * navigation to the API, which sends the browser on to Google and back;
 * linking asks the API for the URL to go to.
 */
export const oauthService = {
  /** The sign-in providers that are on: the buttons to show. */
  async providers(): Promise<string[]> {
    const response = await apiClient.get<{ data: { providers: string[] } }>(
      "/auth/oauth/providers",
    );
    return response.data.data.providers;
  },

  /** Where "Continue with Google" goes; `next` is where to land after. */
  googleSignInUrl(next?: string | null): string {
    const url = `${API_BASE_URL}/auth/oauth/google`;
    return next ? `${url}?next=${encodeURIComponent(next)}` : url;
  },

  async signInMethods(): Promise<SignInMethods> {
    const response = await apiClient.get<{ data: SignInMethods }>("/auth/oauth/accounts");
    return response.data.data;
  },

  /**
   * Start linking Google: resolves with the URL to send the browser to.
   * Needs a recent "Confirm it's you" (the dialog asks if needed).
   */
  async linkGoogle(): Promise<string> {
    const response = await apiClient.post<{ data: { url: string } }>("/auth/oauth/google/link");
    return response.data.data.url;
  },

  /** Unlink Google; refused while it's the only way in. */
  async unlinkGoogle(): Promise<void> {
    await apiClient.delete("/auth/oauth/google");
  },
};

/** What each `?oauth_error=` the API redirects with means. */
export const OAUTH_ERROR_MESSAGES: Record<string, string> = {
  unavailable: "Google sign-in isn't available right now. Try again later.",
  expired: "That Google sign-in expired or was started in another browser. Try again.",
  canceled: "Google sign-in was canceled.",
  email_unverified: "Google hasn't verified that email address, so it can't be used here.",
  account_exists:
    "An account with this email already exists. Sign in with your password, then link Google in Settings → Security.",
  identity_taken: "That Google account is already linked to another Vaultly account.",
  already_linked: "Google is already linked to your account.",
  failed: "Google sign-in didn't work. Try again.",
};

/** The message for an `?oauth_error=` code. */
export function oauthErrorMessage(code: string): string {
  return OAUTH_ERROR_MESSAGES[code] ?? "Google sign-in didn't work. Try again.";
}
