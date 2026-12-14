import { expect, test, type Page } from "@playwright/test";
import { E2E_SOURCE_URL } from "./env";
import { registerUser, signInForFeatureTest } from "./support";

/**
 * Slice 6.2: the source link follows SOURCE_URL, read at run time, and the
 * sign-up page follows the instance's signup mode. The E2E API is one open
 * instance, so the closed and invite-only pages get their instance settings
 * stubbed; the API's own refusals are covered by the integration suite.
 */

test("the footer, the homepage and the user menu link to the instance's source", async ({
  page,
  request,
}) => {
  await page.goto("/");
  const footer = page.getByRole("contentinfo");
  await expect(footer.getByRole("link", { name: "Source code" })).toHaveAttribute(
    "href",
    E2E_SOURCE_URL,
  );
  await expect(footer.getByText("AGPL-3.0-only")).toBeVisible();
  await expect(page.getByRole("link", { name: "Read the source" })).toHaveAttribute(
    "href",
    E2E_SOURCE_URL,
  );

  const email = await registerUser(request);
  await signInForFeatureTest(page, email);
  await page.getByRole("button", { name: /@/ }).first().click();
  await expect(page.getByRole("menuitem", { name: "Source code" })).toHaveAttribute(
    "href",
    E2E_SOURCE_URL,
  );
});

async function stubInstance(page: Page, signupMode: string, setupRequired = false) {
  await page.route("**/api/v1/instance", (route) =>
    route.fulfill({
      json: { data: { signupMode, setupRequired, signupDomainsRestricted: false } },
    }),
  );
}

test("a closed instance shows no sign-up form", async ({ page }) => {
  await stubInstance(page, "closed");
  await page.goto("/signup");
  await expect(page.getByRole("heading", { name: "Sign-up is closed" })).toBeVisible();
  await expect(page.locator("#email")).toHaveCount(0);
  await page.getByRole("link", { name: "Sign in instead" }).click();
  await page.waitForURL("**/signin");
});

test("a closed instance still takes its first account", async ({ page }) => {
  await stubInstance(page, "closed", true);
  await page.goto("/signup");
  await expect(page.getByRole("note")).toHaveText(/first account on this instance/);
  await expect(page.locator("#email")).toBeVisible();
});

test("an invite-only instance says so above the form", async ({ page }) => {
  await stubInstance(page, "invite");
  await page.goto("/signup");
  await expect(page.getByRole("note")).toHaveText(/invite-only/);
  await expect(page.locator("#email")).toBeVisible();
});
