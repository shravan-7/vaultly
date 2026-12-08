import { expect, test, type Page } from "@playwright/test";
import { confirmItsYou, registerUser, signIn } from "./support";

/**
 * Sign in with Google (Slice 4.6, API ADR-053), against the fake provider:
 * a new email signs up, and the same Google account signs back in. An
 * existing account isn't linked by email alone.
 */

/** Choose who signs in on the fake Google page, and continue. */
async function signInAtGoogle(page: Page, email: string, name = "Grace Google"): Promise<void> {
  await expect(page.getByRole("heading", { name: "Fake Google sign-in" })).toBeVisible();
  await page.getByLabel("Email", { exact: true }).fill(email);
  await page.getByLabel("Name", { exact: true }).fill(name);
  await page.getByRole("button", { name: "Continue" }).click();
}

test("sign up with Google, sign out, and sign back in", async ({ page }) => {
  const email = `e2e-google-${crypto.randomUUID()}@example.com`;

  await page.goto("/signup");
  await page.getByRole("link", { name: "Continue with Google" }).click();
  await signInAtGoogle(page, email);
  await page.waitForURL("**/dashboard");

  // The new account: Google linked, no password yet.
  await page.goto("/settings/security");
  const methods = page.getByRole("region", { name: "Sign-in methods" });
  await expect(methods.getByText(`Signs in as ${email}.`, { exact: false })).toBeVisible();
  await expect(methods.getByText("· not set")).toBeVisible();
  await expect(methods.getByRole("button", { name: "Unlink Google" })).toBeDisabled();

  await page
    .getByRole("button", { name: /Grace Google/ })
    .first()
    .click();
  await page.getByRole("menuitem", { name: "Sign out", exact: true }).click();
  await page.waitForURL("**/signin");

  await page.getByRole("link", { name: "Continue with Google" }).click();
  await signInAtGoogle(page, email);
  await page.waitForURL("**/dashboard");
  await page.goto("/settings/security");
  await expect(
    page.getByRole("region", { name: "Sign-in methods" }).getByText(email, { exact: false }),
  ).toBeVisible();
});

test("an existing account isn't linked by email alone", async ({ page, request }) => {
  const email = await registerUser(request, { twoFactor: false });

  await page.goto("/signin");
  await page.getByRole("link", { name: "Continue with Google" }).click();
  await signInAtGoogle(page, email);
  await page.waitForURL("**/signin?oauth_error=account_exists&provider=google");
  await expect(
    page.getByRole("alert").filter({ hasText: "An account with this email already exists" }),
  ).toContainText("Sign in with your password, then link Google in Settings");
});

test("link Google from settings", async ({ page, request }) => {
  const email = await registerUser(request);
  await signIn(page, email);

  await page.goto("/settings/security");
  const methods = page.getByRole("region", { name: "Sign-in methods" });
  const googleRow = methods.getByRole("listitem").filter({ hasText: "Google" });
  await expect(googleRow.getByText("· not linked")).toBeVisible();
  await googleRow.getByRole("button", { name: "Link Google" }).click();
  // Linking needs a recent "Confirm it's you" (Slice 4.4).
  await confirmItsYou(page, email);
  const googleEmail = `e2e-google-${crypto.randomUUID()}@example.com`;
  await signInAtGoogle(page, googleEmail);

  await page.waitForURL(/\/settings\/security/);
  await expect(googleRow.getByText("· linked")).toBeVisible();
  await expect(methods.getByText(googleEmail, { exact: false })).toBeVisible();
});
