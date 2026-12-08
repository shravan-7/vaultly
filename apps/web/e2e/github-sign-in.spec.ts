import { expect, test, type Page } from "@playwright/test";

/**
 * Sign in with GitHub (Slice 4.7, API ADR-054), against the fake GitHub:
 * sign up, then link Google too. The account has no password, so it
 * confirms it's you with GitHub before linking.
 */

/** Choose who signs in on a fake provider's page, and continue. */
async function signInAt(
  page: Page,
  provider: "GitHub" | "Google",
  email: string,
  name = "Octo Cat",
): Promise<void> {
  await expect(page.getByRole("heading", { name: `Fake ${provider} sign-in` })).toBeVisible();
  await page.getByLabel("Email", { exact: true }).fill(email);
  await page.getByLabel("Name", { exact: true }).fill(name);
  await page
    .getByRole("button", { name: provider === "GitHub" ? "Authorize" : "Continue" })
    .click();
}

test("sign up with GitHub, then link Google too", async ({ page }) => {
  const email = `e2e-github-${crypto.randomUUID()}@example.com`;

  await page.goto("/signup");
  await page.getByRole("link", { name: "Continue with GitHub" }).click();
  await signInAt(page, "GitHub", email);
  await page.waitForURL("**/dashboard");

  await page.goto("/settings/security");
  const methods = page.getByRole("region", { name: "Sign-in methods" });
  const githubRow = methods.getByRole("listitem").filter({ hasText: "GitHub" });
  const googleRow = methods.getByRole("listitem").filter({ hasText: "Google" });
  await expect(githubRow.getByText("· linked")).toBeVisible();
  await expect(githubRow.getByRole("button", { name: "Unlink GitHub" })).toBeDisabled();

  // Linking asks "Confirm it's you"; with no password, that's GitHub.
  await googleRow.getByRole("button", { name: "Link Google" }).click();
  const dialog = page.getByRole("dialog", { name: "Confirm it's you" });
  await dialog.getByRole("button", { name: "Confirm with GitHub" }).click();
  await signInAt(page, "GitHub", email);
  await page.waitForURL(/\/settings\/security/);
  await expect(page.getByText("Confirmed", { exact: true })).toBeVisible();

  // Confirmed for 10 minutes: linking goes straight to Google.
  await googleRow.getByRole("button", { name: "Link Google" }).click();
  await signInAt(page, "Google", `e2e-google-${crypto.randomUUID()}@example.com`);
  await page.waitForURL(/\/settings\/security/);
  await expect(googleRow.getByText("· linked")).toBeVisible();
  await expect(githubRow.getByText("· linked")).toBeVisible();
  // With two connected accounts, either can go.
  await expect(githubRow.getByRole("button", { name: "Unlink GitHub" })).toBeEnabled();
});
