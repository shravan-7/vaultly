import { expect, test, type Page } from "@playwright/test";
import { PASSWORD, registerUser, signInForFeatureTest, skewClientClockBehind } from "./support";

/**
 * Slice 12.2 against the live stack, with Chrome's virtual authenticator:
 * add a passkey from Settings → Security, sign in with it alone, use it as
 * the second step after the password, and confirm its own removal with it.
 */

test.skip(
  ({ browserName }) => browserName !== "chromium",
  "only Chromium has a virtual authenticator",
);

/** Gives the page a device that keeps passkeys and passes its PIN check. */
async function addAuthenticator(page: Page) {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("WebAuthn.enable");
  await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: {
      protocol: "ctap2",
      transport: "internal",
      hasResidentKey: true,
      hasUserVerification: true,
      isUserVerified: true,
      automaticPresenceSimulation: true,
    },
  });
}

async function signOut(page: Page) {
  await page.context().clearCookies();
  await page.goto("/signin");
  await expect(page.getByRole("heading", { name: "Open your vault" })).toBeVisible();
}

test("add a passkey, sign in with it, and remove it", async ({ page, request }) => {
  const email = await registerUser(request, { twoFactor: false });
  await addAuthenticator(page);
  await signInForFeatureTest(page, email);

  await page.goto("/settings/security");
  await expect(page.getByText("You have no passkeys yet.")).toBeVisible();
  await page.getByRole("button", { name: "Add a passkey" }).click();
  await page.getByLabel("Name (optional)").fill("Work laptop");
  await page.getByRole("button", { name: "Continue" }).click();
  const confirm = page.getByRole("dialog", { name: "Confirm it's you" });
  await confirm.getByLabel("Your password").fill(PASSWORD);
  await confirm.getByRole("button", { name: "Confirm" }).click();
  await expect(page.getByRole("list", { name: "Backup codes" }).getByRole("listitem")).toHaveCount(
    10,
  );
  await page.getByRole("button", { name: "I've saved them" }).click();
  const mine = page.getByRole("list", { name: "Your passkeys" });
  await expect(mine.getByText("Work laptop")).toBeVisible();
  await expect(page.getByText("10 of 10 backup codes left.")).toBeVisible();

  // Alone: no email, password or code.
  await signOut(page);
  await skewClientClockBehind(page);
  await page.getByRole("button", { name: "Sign in with a passkey" }).click();
  await page.waitForURL("**/dashboard");

  // After the password: the second step.
  await signOut(page);
  await page.locator("#email").fill(email);
  await page.locator("#password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByText("Use your passkey to finish signing in.")).toBeVisible();
  await page.getByRole("button", { name: "Use a passkey" }).click();
  await page.waitForURL("**/dashboard");

  // Removing it asks to confirm it's you, which the passkey itself does.
  await page.goto("/settings/security");
  await page.getByRole("button", { name: "Remove Work laptop" }).click();
  await page.getByRole("button", { name: "Remove passkey" }).click();
  await confirm.getByRole("button", { name: "Use a passkey" }).click();
  await expect(page.getByText("You have no passkeys yet.")).toBeVisible();
  await page.reload();
  await expect(page.getByText("You have no passkeys yet.")).toBeVisible();
});
