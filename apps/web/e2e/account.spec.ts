import { expect, test, type Page } from "@playwright/test";
import {
  PASSWORD,
  linkTo,
  readEmail,
  registerUser,
  signInForFeatureTest,
  skewClientClockBehind,
} from "./support";

/**
 * Account self-service (Slice 7.2) against the live stack: a new password
 * signs in, and a new email takes effect once its link, delivered to
 * Mailpit, is opened.
 */

const NEW_PASSWORD = "AnotherStrongPassword123!";

/** Answer the "Confirm it's you" dialog with the password. */
async function confirmWithPassword(page: Page, password: string) {
  const dialog = page.getByRole("dialog", { name: "Confirm it's you" });
  await dialog.getByLabel("Your password").fill(password);
  await dialog.getByRole("button", { name: "Confirm" }).click();
}

test("change the password, then sign in with the new one", async ({ browser, page, request }) => {
  const email = await registerUser(request, { twoFactor: false });
  await signInForFeatureTest(page, email);

  await page.goto("/settings/security");
  // Typing before the page is interactive is lost (the form only sees input
  // it has handlers for): wait for something only the running app shows.
  await expect(page.getByRole("list", { name: "Sessions" })).toBeVisible();
  await page.getByLabel("New password", { exact: true }).fill(NEW_PASSWORD);
  await page.getByLabel("Confirm new password").fill(NEW_PASSWORD);
  await page.getByRole("button", { name: "Change password" }).click();
  await confirmWithPassword(page, PASSWORD);
  await expect(page.getByText("Password changed")).toBeVisible();

  // This browser carries on: the API handed it a new session.
  await page.goto("/settings/profile");
  await expect(page.getByLabel("Name")).toBeVisible();

  await readEmail(request, email, "Your Vaultly password was changed");

  // A fresh browser signs in with the new password, not the old one.
  const fresh = await browser.newContext();
  const other = await fresh.newPage();
  await skewClientClockBehind(other);
  await other.goto("/signin");
  await other.locator("#email").fill(email);
  await other.locator("#password").fill(PASSWORD);
  await other.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(other.getByText("Invalid email or password.")).toBeVisible();
  await other.locator("#password").fill(NEW_PASSWORD);
  await other.getByRole("button", { name: "Sign in", exact: true }).click();
  await other.waitForURL("**/dashboard");
  await fresh.close();
});

test("change the email through the link sent to the new address", async ({ page, request }) => {
  const email = await registerUser(request, { twoFactor: false });
  const newEmail = `new-${email}`;
  await signInForFeatureTest(page, email);

  await page.goto("/settings/profile");
  await page.getByRole("button", { name: "Change email" }).click();
  await page.getByLabel("New email").fill(newEmail);
  await page.getByRole("button", { name: "Send link" }).click();
  await confirmWithPassword(page, PASSWORD);
  await expect(page.getByRole("status")).toContainText(`We sent a link to ${newEmail}`);

  const link = linkTo(
    await readEmail(request, newEmail, "Confirm your new email"),
    "/confirm-email#token=",
  );
  await page.goto(link);
  await expect(page.getByRole("heading", { name: "Email changed" })).toBeVisible();
  // The token is gone from the address bar.
  expect(new URL(page.url()).hash).toBe("");

  await page.getByRole("link", { name: "Back to your profile" }).click();
  await expect(page.getByText(newEmail, { exact: true })).toBeVisible();
  // The old address is told where the account went.
  expect(await readEmail(request, email, "email was changed")).toContain(newEmail);
});
