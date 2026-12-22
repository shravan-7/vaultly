import { API_BASE_URL, apiClient } from "./api-client";

/**
 * A sign-in provider (Slices 4.6, 4.7, 9.4). `oidc` is the operator's
 * OpenID Connect provider, named by the instance (OIDC_DISPLAY_NAME).
 */
export type Provider = "oidc" | "google" | "github";

/** Providers in the order the app shows them: the instance's own first. */
export const PROVIDERS: readonly Provider[] = ["oidc", "google", "github"];

/** How each provider is named in the UI, until the instance names its own. */
const PROVIDER_NAMES: Record<Provider, string> = {
  oidc: "single sign-on",
  google: "Google",
  github: "GitHub",
};

/** The instance's name for its OpenID Connect provider, once it's known. */
let oidcName: string | null = null;

/** The display name for a provider id, or a neutral one for anything else. */
export function providerName(provider: string | null | undefined): string {
  if (provider === "oidc" && oidcName) return oidcName;
  return PROVIDER_NAMES[provider as Provider] ?? "the provider";
}

/** What the instance offers for signing in. */
export interface ProviderInfo {
  /** The providers that are on. */
  providers: string[];
  /** The OpenID Connect provider's name, when it's on. */
  oidcName?: string;
  /**
   * New accounts come through single sign-on, and an account linked to it
   * signs in only through it (ADR-072).
   */
  ssoRequired: boolean;
  /** Passkeys work on this instance's address (Slice 12.2). */
  passkeys?: boolean;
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
  /** Single sign-on is required and this account must link it first. */
  ssoLinkRequired: boolean;
}

/**
 * Sign in with a provider (API ADR-053, ADR-054). Signing in is a browser
 * navigation to the API, which sends the browser on to the provider and
 * back; linking asks the API for the URL to go to.
 */
export const oauthService = {
  /** The sign-in providers that are on (the buttons to show), and SSO. */
  async providers(): Promise<ProviderInfo> {
    const response = await apiClient.get<{ data: ProviderInfo }>("/auth/oauth/providers");
    const info = response.data.data;
    if (info.oidcName) oidcName = info.oidcName;
    return info;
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
    sso_required: `This instance signs in through ${providerName("oidc")}. Use that button instead.`,
  };
}

/** The message for an `?oauth_error=` code from `provider`. */
export function oauthErrorMessage(code: string, provider?: string | null): string {
  const message = messages(providerName(provider))[code] ?? "Signing in didn't work. Try again.";
  return message.charAt(0).toUpperCase() + message.slice(1);
}
