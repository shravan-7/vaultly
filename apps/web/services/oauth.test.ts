import { describe, expect, it } from "vitest";
import { oauthErrorMessage, oauthService } from "./oauth";
import { API_BASE_URL } from "./api-client";

describe("oauthService (Slice 4.6)", () => {
  it("builds the sign-in link, carrying next", () => {
    expect(oauthService.googleSignInUrl()).toBe(`${API_BASE_URL}/auth/oauth/google`);
    expect(oauthService.googleSignInUrl("/invite?token=a b")).toBe(
      `${API_BASE_URL}/auth/oauth/google?next=%2Finvite%3Ftoken%3Da%20b`,
    );
  });

  it("explains each error, and anything unknown generically", () => {
    expect(oauthErrorMessage("account_exists")).toMatch(/link Google in Settings/);
    expect(oauthErrorMessage("canceled")).toBe("Google sign-in was canceled.");
    expect(oauthErrorMessage("<script>")).toBe("Google sign-in didn't work. Try again.");
  });
});
