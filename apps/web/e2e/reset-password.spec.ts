import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import { PASSWORD, linkTo, readEmail, registerUser } from "./support";

/**
 * Slice 2.2 against the live stack: forgot password → the worker emails a
 * reset link to Mailpit → a new password → sign in with it. The owner gets a
 * "password changed" notice, and the link is single-use.
 */

const NEW_PASSWORD = "BrandNewPassword123!";

test("forgot password, reset by email, sign in with the new password", async ({
  page,
  request,
}) => {
  const email = await registerUser(request, { twoFactor: false });

  await page.goto("/signin");
  // A click while the page is still starting up can be lost.
  await expect(async () => {
    if (new URL(page.url()).pathname === "/signin") {
      await page.getByRole("link", { name: "Forgot password?" }).click({ timeout: 1_000 });
    }
    await page.waitForURL("**/forgot-password", { timeout: 3_000 });
  }).toPass();
  // The address changes first; until the page does, #email is still sign-in's.
  await expect(page.getByRole("heading", { name: "Forgot your password?" })).toBeVisible();
  await page.locator("#email").fill(email);
  await page.getByRole("button", { name: "Send reset link" }).click();
  await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();

  const link = linkTo(
    await readEmail(request, email, "Reset your Vaultly password"),
    "/reset-password#token=",
  );
  await page.goto(link);
  await page.locator("#password").fill(NEW_PASSWORD);
  await page.locator("#confirmPassword").fill(NEW_PASSWORD);
  await page.getByRole("button", { name: "Save new password" }).click();

  // Signed out everywhere, landed on sign-in with a notice, and the token
  // is gone from the URL.
  await page.waitForURL("**/signin?reset=1");
  expect(new URL(page.url()).hash).toBe("");
  await expect(page.getByRole("status")).toContainText("Password changed");

  // The old password no longer works; the new one does.
  const old = await request.post(`${API_BASE}/auth/login`, {
    data: { email, password: PASSWORD },
  });
  expect(old.status()).toBe(401);
  await page.locator("#email").fill(email);
  await page.locator("#password").fill(NEW_PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.waitForURL("**/dashboard");

  // The owner was told.
  const notice = await readEmail(request, email, "Your Vaultly password was changed");
  expect(notice).toContain("/forgot-password");
  expect(notice).not.toContain("#token=");

  // The reset link is single-use.
  await page.goto(link);
  await page.locator("#password").fill("AnotherPassword123!");
  await page.locator("#confirmPassword").fill("AnotherPassword123!");
  await page.getByRole("button", { name: "Save new password" }).click();
  await expect(page.getByRole("heading", { name: "This link doesn't work" })).toBeVisible();
});

test("an unknown email gets the same answer, and a bad link offers a new one", async ({ page }) => {
  await page.goto("/forgot-password");
  await page.locator("#email").fill(`nobody-${Date.now()}@example.com`);
  await page.getByRole("button", { name: "Send reset link" }).click();
  await expect(page.getByRole("heading", { name: "Check your email" })).toBeVisible();

  await page.goto("/reset-password");
  await expect(page.getByRole("heading", { name: "This link doesn't work" })).toBeVisible();
  await page.getByRole("link", { name: "Get a new link" }).click();
  await page.waitForURL("**/forgot-password");
});
