import { describe, expect, it } from "vitest";
import { oauthErrorMessage, oauthService, providerName } from "./oauth";
import { API_BASE_URL } from "./api-client";

describe("oauthService (Slices 4.6, 4.7)", () => {
  it("builds each provider's sign-in link, carrying next", () => {
    expect(oauthService.signInUrl("google")).toBe(`${API_BASE_URL}/auth/oauth/google`);
    expect(oauthService.signInUrl("github", "/invite?token=a b")).toBe(
      `${API_BASE_URL}/auth/oauth/github?next=%2Finvite%3Ftoken%3Da%20b`,
    );
  });

  it("explains each error for its provider, and anything unknown generically", () => {
    expect(oauthErrorMessage("account_exists", "github")).toMatch(/link GitHub in Settings/);
    expect(oauthErrorMessage("canceled", "google")).toBe("Google sign-in was canceled.");
    expect(oauthErrorMessage("canceled")).toBe("The provider sign-in was canceled.");
    expect(oauthErrorMessage("<script>", "github")).toBe("Signing in didn't work. Try again.");
    expect(oauthErrorMessage("signup_closed", "google")).toMatch(/isn't taking new accounts/);
    expect(oauthErrorMessage("signup_invite_required", "github")).toMatch(/invite-only.*GitHub/);
    expect(oauthErrorMessage("signup_domain_not_allowed", "google")).toMatch(
      /email domains.*Google/,
    );
  });

  it("names providers, and nothing else", () => {
    expect(providerName("github")).toBe("GitHub");
    expect(providerName("<b>")).toBe("the provider");
  });

  it("names single sign-on until the instance names it", () => {
    expect(providerName("oidc")).toBe("single sign-on");
    expect(oauthErrorMessage("sso_required", "google")).toBe(
      "This instance signs in through single sign-on. Use that button instead.",
    );
  });
});
