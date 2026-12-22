import { expect, test } from "@playwright/test";
import { registerUser, signInForFeatureTest } from "./support";

/**
 * Active sessions (Slice 7.3) against the live stack: two browsers signed
 * in, one signs the other out, and only the other has to sign in again.
 */
test("two browsers: one signs the other out", async ({ browser, request }) => {
  const email = await registerUser(request, { twoFactor: false });

  const deviceA = await browser.newContext();
  const deviceB = await browser.newContext();
  const pageA = await deviceA.newPage();
  const pageB = await deviceB.newPage();
  await signInForFeatureTest(pageA, email);
  await signInForFeatureTest(pageB, email);

  await pageA.goto("/settings/security");
  const sessions = pageA.getByRole("list", { name: "Sessions" });
  await expect(sessions.getByRole("listitem")).toHaveCount(2);
  await expect(sessions.getByText("This session")).toHaveCount(1);

  // The one that isn't this session is B's.
  await sessions.getByRole("button", { name: /^Sign out / }).click();
  await expect(pageA.getByText("Session signed out")).toBeVisible();
  await expect(sessions.getByRole("listitem")).toHaveCount(1);

  // B is out at once: its next page sends it to sign in. The page it has
  // open may notice first and get there before this navigation does, which
  // Chromium reports in either of two ways.
  await pageB.goto("/vaults").catch((error: unknown) => {
    if (!/interrupted by another navigation|net::ERR_ABORTED/.test(String(error))) throw error;
  });
  await pageB.waitForURL("**/signin**");

  // A carries on, even after B's browser tried its old session again.
  await pageA.reload();
  await expect(sessions.getByRole("listitem")).toHaveCount(1);
  await expect(pageA).toHaveURL(/\/settings\/security$/);

  await deviceA.close();
  await deviceB.close();
});
