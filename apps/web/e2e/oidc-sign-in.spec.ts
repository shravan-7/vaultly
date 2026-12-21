import { expect, test, type Page } from "@playwright/test";
import { confirmItsYou, registerUser, signIn } from "./support";

/**
 * Sign in with the instance's own OpenID Connect provider (Slice 9.4, API
 * ADR-072), named by OIDC_DISPLAY_NAME ("Acme SSO" here). The E2E stack
 * points it at the same fake provider as Google, so its page is the fake's.
 */

/** Choose who signs in on the fake provider's page, and continue. */
async function signInAtProvider(page: Page, email: string, name = "Sam Sso"): Promise<void> {
  await expect(page.getByRole("heading", { name: "Fake Google sign-in" })).toBeVisible();
  await page.getByLabel("Email", { exact: true }).fill(email);
  await page.getByLabel("Name", { exact: true }).fill(name);
  await page.getByRole("button", { name: "Continue" }).click();
}

test("sign up through single sign-on, sign out, and sign back in", async ({ page }) => {
  const email = `e2e-sso-${crypto.randomUUID()}@example.com`;

  await page.goto("/signin");
  await page.getByRole("link", { name: "Continue with Acme SSO" }).click();
  await signInAtProvider(page, email);
  await page.waitForURL("**/dashboard");

  await page.goto("/settings/security");
  const methods = page.getByRole("region", { name: "Sign-in methods" });
  const row = methods.getByRole("listitem").filter({ hasText: "Acme SSO" });
  await expect(row.getByText(`Signs in as ${email}.`, { exact: false })).toBeVisible();
  await expect(row.getByText("· linked")).toBeVisible();

  await page
    .getByRole("button", { name: /Sam Sso/ })
    .first()
    .click();
  await page.getByRole("menuitem", { name: "Sign out", exact: true }).click();
  await page.waitForURL("**/signin");

  await page.getByRole("link", { name: "Continue with Acme SSO" }).click();
  await signInAtProvider(page, email);
  await page.waitForURL("**/dashboard");
});

test("link single sign-on from settings", async ({ page, request }) => {
  const email = await registerUser(request);
  await signIn(page, email);

  await page.goto("/settings/security");
  const methods = page.getByRole("region", { name: "Sign-in methods" });
  const row = methods.getByRole("listitem").filter({ hasText: "Acme SSO" });
  await expect(row.getByText("· not linked")).toBeVisible();
  await row.getByRole("button", { name: "Link Acme SSO" }).click();
  await confirmItsYou(page, email);
  const ssoEmail = `e2e-sso-link-${crypto.randomUUID()}@example.com`;
  await signInAtProvider(page, ssoEmail);
  await page.waitForURL(/\/settings\/security/);
  await expect(page.getByText("Acme SSO linked")).toBeVisible();
  await expect(row.getByText(`Signs in as ${ssoEmail}.`, { exact: false })).toBeVisible();
});
