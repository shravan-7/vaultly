import { expect, test } from "@playwright/test";
import {
  AuthTraffic,
  ignoreOwnRedirect,
  registerUser,
  routeDataThroughRealAuth,
  signIn,
  skewClientClockBehind,
} from "./support";

/**
 * "Sign out everywhere" from the user menu ends the user's sessions on every
 * device, through the real API (POST /auth/logout-all, API ADR-025).
 */
test("sign out everywhere ends the session on every device", async ({ browser, request }) => {
  const email = await registerUser(request);

  // Two devices: separate browser contexts, so separate cookie jars.
  const deviceA = await browser.newContext();
  const deviceB = await browser.newContext();
  const pageA = await deviceA.newPage();
  const pageB = await deviceB.newPage();
  const trafficB = new AuthTraffic(pageB);
  for (const [page, traffic] of [
    [pageA, new AuthTraffic(pageA)],
    [pageB, trafficB],
  ] as const) {
    await routeDataThroughRealAuth(page, traffic);
    await skewClientClockBehind(page);
    await signIn(page, email);
    // Let the shell finish its first data load. Otherwise device A can sign
    // out everywhere while device B's first requests are in flight, and B
    // redirects itself to /signin in the middle of the reload below.
    await expect(page.getByText("E2E Workspace").first()).toBeVisible();
  }

  // Device A: open the user menu and sign out everywhere.
  await pageA
    .getByRole("button", { name: /E2E User/ })
    .first()
    .click();
  await pageA.getByRole("menuitem", { name: "Sign out everywhere" }).click();
  await expect(pageA).toHaveURL(/\/signin$/);
  expect((await deviceA.cookies()).find((c) => c.name === "vaultly_refresh")).toBeUndefined();

  // Device B never asked to sign out, but its session is gone too: reloading
  // drops the in-memory token, the refresh is rejected, and it lands on /signin.
  // Wait only for the reload to commit: the app's own redirect to /signin can
  // start before the reloaded page's load event, or even before the reload
  // commits (both seen in CI).
  await pageB.reload({ waitUntil: "commit" }).catch(ignoreOwnRedirect);
  await expect.poll(() => trafficB.refreshes).toEqual([401]);
  // With the page to come back to, when the app hears of it before the reload.
  await expect(pageB).toHaveURL(/\/signin(\?next=%2Fdashboard)?$/);

  await deviceA.close();
  await deviceB.close();
});
