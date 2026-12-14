import { API_BASE_URL, apiClient } from "./api-client";

/** A sign-in provider (Slices 4.6, 4.7). */
export type Provider = "google" | "github";

/** Providers in the order the app shows them. */
export const PROVIDERS: readonly Provider[] = ["google", "github"];

/** How each provider is named in the UI. */
export const PROVIDER_NAMES: Record<Provider, string> = { google: "Google", github: "GitHub" };

/** The display name for a provider id, or a neutral one for anything else. */
export function providerName(provider: string | null | undefined): string {
  return PROVIDER_NAMES[provider as Provider] ?? "the provider";
}

/** A sign-in identity linked to the account. */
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
 * Sign in with a provider (API ADR-053, ADR-054). Signing in is a browser
 * navigation to the API, which sends the browser on to the provider and
 * back; linking asks the API for the URL to go to.
 */
export const oauthService = {
  /** The sign-in providers that are on: the buttons to show. */
  async providers(): Promise<string[]> {
    const response = await apiClient.get<{ data: { providers: string[] } }>(
      "/auth/oauth/providers",
    );
    return response.data.data.providers;
  },

  /** Where "Continue with …" goes; `next` is where to land after. */
  signInUrl(provider: Provider, next?: string | null): string {
    const url = `${API_BASE_URL}/auth/oauth/${provider}`;
    return next ? `${url}?next=${encodeURIComponent(next)}` : url;
  },

  async signInMethods(): Promise<SignInMethods> {
    const response = await apiClient.get<{ data: SignInMethods }>("/auth/oauth/accounts");
    return response.data.data;
  },

  /**
   * Start linking a provider: resolves with the URL to send the browser to.
   * Needs a recent "Confirm it's you" (the dialog asks if needed).
   */
  async link(provider: Provider): Promise<string> {
    const response = await apiClient.post<{ data: { url: string } }>(
      `/auth/oauth/${provider}/link`,
    );
    return response.data.data.url;
  },

  /** Unlink a provider; refused while it's the only way in. */
  async unlink(provider: Provider): Promise<void> {
    await apiClient.delete(`/auth/oauth/${provider}`);
  },
};

/** What each `?oauth_error=` the API redirects with means. */
function messages(name: string): Record<string, string> {
  return {
    unavailable: `Signing in with ${name} isn't available right now. Try again later.`,
    expired: `That ${name} sign-in expired or was started in another browser. Try again.`,
    canceled: `${name} sign-in was canceled.`,
    email_unverified: `${name} hasn't verified that account's email address, so it can't be used here.`,
    account_exists: `An account with this email already exists. Sign in with your password, then link ${name} in Settings → Security.`,
    identity_taken: `That ${name} account is already linked to another Vaultly account.`,
    already_linked: `${name} is already linked to your account.`,
    signup_closed:
      "This instance isn't taking new accounts. Ask whoever runs it to create one for you.",
    signup_invite_required: `This instance is invite-only, and there's no invitation for that ${name} account's email address.`,
    signup_domain_not_allowed: `This instance only takes accounts from certain email domains, and that ${name} account's isn't one.`,
  };
}

/** The message for an `?oauth_error=` code from `provider`. */
export function oauthErrorMessage(code: string, provider?: string | null): string {
  const message = messages(providerName(provider))[code] ?? "Signing in didn't work. Try again.";
  return message.charAt(0).toUpperCase() + message.slice(1);
}
