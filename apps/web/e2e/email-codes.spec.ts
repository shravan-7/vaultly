import { expect, test, type APIRequestContext } from "@playwright/test";
import {
  PASSWORD,
  readEmail,
  registerUser,
  signInForFeatureTest,
  skewClientClockBehind,
} from "./support";

/**
 * Slice 4.3 against the live stack: turn on email codes from Settings →
 * Security (confirmed by a code from Mailpit), then sign in on another
 * device with a code emailed on request.
 */

const SUBJECT = "Your Vaultly verification code";

/** The newest code emailed to `email` that isn't `previous`. */
async function emailedCode(
  request: APIRequestContext,
  email: string,
  previous?: string,
): Promise<string> {
  let code = "";
  await expect
    .poll(
      async () => {
        const text = await readEmail(request, email, SUBJECT);
        code = text.match(/^\s*(\d{6})\s*$/m)?.[1] ?? "";
        return code !== "" && code !== previous;
      },
      { timeout: 20_000 },
    )
    .toBe(true);
  return code;
}

test("turn on email codes, then sign in with one", async ({ page, browser, request }) => {
  const email = await registerUser(request, { twoFactor: false });
  await signInForFeatureTest(page, email);

  await page.goto("/settings/security");
  await page.getByRole("button", { name: "Turn on email codes" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Password").fill(PASSWORD);
  await dialog.getByRole("button", { name: "Send code" }).click();
  const setupCode = await emailedCode(request, email);
  await dialog.getByLabel("Code from the email").fill(setupCode);
  await dialog.getByRole("button", { name: "Turn on" }).click();
  await expect(
    dialog.getByRole("list", { name: "Backup codes" }).getByRole("listitem"),
  ).toHaveCount(10);
  await dialog.getByRole("button", { name: "I've saved them" }).click();
  await expect(page.getByText("Email codes · on")).toBeVisible();

  // Another device: the password, then a code by email.
  const other = await browser.newContext();
  const device = await other.newPage();
  await skewClientClockBehind(device);
  await device.goto("/signin");
  await device.locator("#email").fill(email);
  await device.locator("#password").fill(PASSWORD);
  await device.getByRole("button", { name: "Sign in", exact: true }).click();
  await device.getByRole("button", { name: "Email me a code" }).click();
  await expect(device.getByText("We emailed you a 6-digit code.")).toBeVisible();
  const signInCode = await emailedCode(request, email, setupCode);
  await device.getByLabel("Authentication code").fill(signInCode);
  await device.getByRole("button", { name: "Verify" }).click();
  await device.waitForURL("**/dashboard");
  await other.close();
});
