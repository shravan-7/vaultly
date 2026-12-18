import { describe, expect, it } from "vitest";
import { isServiceAccountEmail, shownEmail } from "./identity";

describe("service account addresses", () => {
  it("recognizes the reserved domain, in any case", () => {
    expect(isServiceAccountEmail("4f1c@service-accounts.vaultly.invalid")).toBe(true);
    expect(isServiceAccountEmail("X@SERVICE-ACCOUNTS.VAULTLY.INVALID")).toBe(true);
    expect(isServiceAccountEmail("ada@example.com")).toBe(false);
    expect(isServiceAccountEmail("ada@evil-service-accounts.vaultly.invalid.example")).toBe(false);
  });

  it("shows people's addresses and hides a service account's", () => {
    expect(shownEmail("ada@example.com")).toBe("ada@example.com");
    expect(shownEmail("4f1c@service-accounts.vaultly.invalid")).toBe("service account");
  });
});
