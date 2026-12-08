import { expect, test, type Page } from "@playwright/test";
import {
  PASSWORD,
  registerUser,
  signInForFeatureTest,
  skewClientClockBehind,
  totpCode,
} from "./support";

/**
 * Slice 4.2 against the live stack: turn on an authenticator app from
 * Settings → Security, save the backup codes, then sign in with a code
 * from the app, and again with a backup code.
 */

async function passwordStep(page: Page, email: string) {
  await skewClientClockBehind(page);
  await page.goto("/signin");
  await page.locator("#email").fill(email);
  await page.locator("#password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByLabel("Authentication code")).toBeVisible();
}

test("set up TOTP, then sign in with an app code and with a backup code", async ({
  page,
  browser,
  request,
}) => {
  const email = await registerUser(request, { twoFactor: false });
  await signInForFeatureTest(page, email);

  await page.goto("/settings/security");
  await page.getByRole("button", { name: "Set up authenticator app" }).click();
  const setup = page.getByRole("dialog");
  await setup.getByLabel("Password").fill(PASSWORD);
  await setup.getByRole("button", { name: "Continue" }).click();
  await expect(setup.getByRole("img", { name: /QR code/ })).toBeVisible();
  const secret = (await setup.getByLabel("Setup key").textContent())?.trim() ?? "";
  expect(secret).toMatch(/^[A-Z2-7]+$/);
  await setup.getByLabel("Code from the app").fill(totpCode(secret));
  await setup.getByRole("button", { name: "Turn on" }).click();

  const codes = setup.getByRole("list", { name: "Backup codes" }).getByRole("listitem");
  await expect(codes).toHaveCount(10);
  const backup = (await codes.first().textContent())?.trim() ?? "";
  await setup.getByRole("button", { name: "I've saved them" }).click();
  await expect(page.getByText("Two-factor authentication is on")).toBeVisible();
  await expect(page.getByText("10 of 10 backup codes left.")).toBeVisible();

  // A new device: the password alone isn't enough. The code that turned it
  // on was spent, so use the app's next one.
  const second = await browser.newContext();
  const other = await second.newPage();
  await passwordStep(other, email);
  await other.getByLabel("Authentication code").fill(totpCode(secret, Date.now() + 30_000));
  await other.getByRole("button", { name: "Verify" }).click();
  await other.waitForURL("**/dashboard");
  await second.close();

  // And another, with a backup code.
  const third = await browser.newContext();
  const another = await third.newPage();
  await passwordStep(another, email);
  await another.getByRole("button", { name: "Use a backup code instead" }).click();
  await another.getByLabel("Backup code").fill(backup);
  await another.getByRole("button", { name: "Verify" }).click();
  await another.waitForURL("**/dashboard");
  await another.goto("/settings/security");
  await expect(another.getByText("9 of 10 backup codes left.")).toBeVisible();
  await third.close();
});
