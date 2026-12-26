import { expect, test, type Page } from "@playwright/test";
import { API_BASE } from "./env";
import {
  AuthTraffic,
  messages,
  PASSWORD,
  registerUser,
  routeDataThroughRealAuth,
  seedWorkspace,
  signIn,
  signInForFeatureTest,
  skewClientClockBehind,
  waitForServerSideExpiry,
} from "./support";

/**
 * #56: the session layer's recovery paths against the live API.
 *
 * Every scenario signs in through the real /signin form, and the access-token
 * expiry, the refresh-token rotation, and the reuse detection all happen in
 * the real API over the real HttpOnly cookie. See support.ts for why the
 * client clock is skewed and how the not-yet-built data endpoints reach the
 * API's auth layer.
 */

/** The persisted half of the session store (lib/auth/store.ts). */
async function persistedSession(page: Page): Promise<{ isAuthenticated?: boolean } | null> {
  return page.evaluate(() => {
    const raw = window.sessionStorage.getItem("vaultly-auth");
    return raw ? (JSON.parse(raw) as { state: { isAuthenticated?: boolean } }).state : null;
  });
}

/**
 * No error surface is showing: the (app) error boundary, a toast, or any
 * alert.
 */
async function expectNoErrorUI(page: Page): Promise<void> {
  await expect(page.getByText("This page failed to load")).toHaveCount(0);
  await expect(page.locator('[role="alert"]')).toHaveCount(0);
  await expect(messages(page)).toHaveCount(0);
}

test.describe("access-token expiry recovery against the live API", () => {
  test("A: mid-session expiry recovers transparently (401 → one refresh → retry)", async ({
    page,
    request,
  }) => {
    const email = await registerUser(request);
    const traffic = new AuthTraffic(page);
    await routeDataThroughRealAuth(page, traffic);
    await skewClientClockBehind(page);
    await signIn(page, email);

    // The shell loads with the sign-in token: no refresh needed.
    await expect.poll(() => traffic.statuses("access-requests")).toEqual([200]);
    expect(traffic.refreshes).toEqual([]);
    await expect(page.getByText("E2E Workspace").first()).toBeVisible();

    // The token dies server-side while the client still believes it is fresh.
    await waitForServerSideExpiry(page);
    const mark = traffic.mark();

    // Trigger: the pending-requests badge's 60s background refetch.
    await page.clock.runFor(60_000);

    // The data request 401s once, exactly one refresh rotates the session,
    // and the retry succeeds with the new token.
    await expect.poll(() => traffic.statuses("access-requests", mark)).toEqual([401, 200]);
    const phase = traffic.since(mark);
    expect(phase.refreshes).toEqual([200]);
    const [expired, retried] = phase.data.map((call) => call.authorization);
    expect(retried).toMatch(/^Bearer /);
    expect(retried).not.toEqual(expired);

    // The user stays put: no redirect, no error UI, session intact.
    await expect(page).toHaveURL(/\/dashboard$/);
    await expect(page.getByText("E2E Workspace").first()).toBeVisible();
    await expectNoErrorUI(page);
    expect((await persistedSession(page))?.isAuthenticated).toBe(true);
  });

  test("B: concurrent requests at expiry share a single refresh", async ({
    page,
    context,
    request,
  }) => {
    const email = await registerUser(request);
    const traffic = new AuthTraffic(page);
    await routeDataThroughRealAuth(page, traffic);
    await skewClientClockBehind(page);
    await signIn(page, email);
    await expect.poll(() => traffic.statuses("access-requests")).toEqual([200]);

    await waitForServerSideExpiry(page);
    // Make both shell queries stale (staleTime 30s) without reaching the badge's
    // 60s interval, so only the reconnect below triggers them.
    await page.clock.runFor(35_000);
    const mark = traffic.mark();

    // Trigger: a network reconnect (think laptop waking from sleep) refetches
    // every stale query at once, so both go out with the same expired token.
    await context.setOffline(true);
    await context.setOffline(false);

    await expect.poll(() => traffic.statuses("workspaces", mark)).toEqual([401, 200]);
    await expect.poll(() => traffic.statuses("access-requests", mark)).toEqual([401, 200]);

    // Two 401s, ONE refresh. A second refresh would present the already-rotated
    // cookie and be rejected as reuse, ending the session.
    const phase = traffic.since(mark);
    expect(phase.refreshes).toEqual([200]);

    // Both retries carry the same new token.
    const retries = phase.data.filter((call) => call.status === 200).map((c) => c.authorization);
    const expired = phase.data.filter((call) => call.status === 401).map((c) => c.authorization);
    expect(new Set(retries).size).toBe(1);
    expect(retries[0]).not.toEqual(expired[0]);

    await expect(page).toHaveURL(/\/dashboard$/);
    expect((await persistedSession(page))?.isAuthenticated).toBe(true);
  });

  test("a refresh that gets no answer doesn't sign the user out", async ({ page, request }) => {
    const email = await registerUser(request);
    await seedWorkspace(request, email, "Acme");
    await signInForFeatureTest(page, email);

    // The API is away: a restart, a dropped connection, or a page left early.
    let cutOff = 0;
    const refresh = `${API_BASE}/auth/refresh`;
    await page.route(refresh, (route) => {
      cutOff += 1;
      return route.abort();
    });
    // A reload drops the access token, so the page has to ask for one.
    await page.reload();
    await expect.poll(() => cutOff).toBeGreaterThan(0);
    await expect(page).toHaveURL(/\/dashboard$/);
    expect((await persistedSession(page))?.isAuthenticated).toBe(true);

    await page.unroute(refresh);
    await page.goto("/vaults");
    await expect(page.getByRole("heading", { name: "Vaults", exact: true })).toBeVisible();
    await expect(page).toHaveURL(/\/vaults$/);
  });

  test("a reload asks for nothing before it has a token", async ({ page, request }) => {
    const email = await registerUser(request);
    await seedWorkspace(request, email, "Acme");
    await signInForFeatureTest(page, email);
    const asked: string[] = [];
    page.on("response", (res) => {
      if (!res.url().startsWith(API_BASE) || res.request().method() === "OPTIONS") return;
      asked.push(`${res.status()} ${new URL(res.url()).pathname}`);
    });
    await page.goto("/vaults");
    await expect(page.getByRole("heading", { name: "Vaults", exact: true })).toBeVisible();
    await expect.poll(() => asked.filter((a) => a.endsWith("/workspaces"))).not.toEqual([]);
    await expect.poll(() => asked.filter((a) => a.endsWith("/vaults"))).not.toEqual([]);
    expect(asked.filter((a) => a.startsWith("401"))).toEqual([]);
  });

  test("signing in again after the session ended goes back to where you were", async ({
    page,
    context,
    request,
  }) => {
    const email = await registerUser(request, { twoFactor: false });
    await seedWorkspace(request, email, "Acme");
    await signInForFeatureTest(page, email);

    // The cookie is gone; this tab still believes it's signed in.
    await context.clearCookies();
    const found = page.waitForResponse(
      (res) => res.url() === `${API_BASE}/auth/refresh` && res.status() === 401,
    );
    await page.goto("/secrets", { waitUntil: "commit" });
    await page.locator("#email").fill(email);
    await found;
    await expect.poll(async () => (await persistedSession(page))?.isAuthenticated).toBe(false);
    await page.locator("#password").fill(PASSWORD);
    await expect(page.locator("#email")).toHaveValue(email);
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await expect(page).toHaveURL(/\/secrets$/);
  });

  test("C: a replayed, rotated-out refresh cookie is rejected and signs the user out", async ({
    page,
    context,
    request,
  }) => {
    const email = await registerUser(request);
    const traffic = new AuthTraffic(page);
    await routeDataThroughRealAuth(page, traffic);
    // Skewed like A and B so the short E2E TTL never looks "due" to the client,
    // so the only refreshes are the ones this scenario causes.
    await skewClientClockBehind(page);
    await signIn(page, email);
    await expect.poll(() => traffic.statuses("workspaces")).toEqual([200]);

    const refreshCookie = async () =>
      (await context.cookies()).find((cookie) => cookie.name === "vaultly_refresh");
    const original = await refreshCookie();
    if (!original) throw new Error("sign-in must set the vaultly_refresh cookie");

    // Rotate: a reload drops the in-memory access token, so the first data
    // request refreshes, and the API rotates the cookie.
    await page.reload();
    await expect.poll(() => traffic.refreshes).toEqual([200]);
    const rotated = await refreshCookie();
    if (!rotated) throw new Error("rotation must re-set the vaultly_refresh cookie");
    expect(rotated.value).not.toEqual(original.value);

    // Within 10 seconds of a rotation the API can't tell a replay from a
    // second tab or a lost response, and hands back the same successor (API
    // ADR-037). A stolen copy is replayed later than that: wait out the window.
    await page.waitForTimeout(11_000);

    // Replay the pre-rotation cookie, as an attacker holding a stolen copy would.
    await context.addCookies([original]);
    await page.reload();

    // The reuse is treated as theft: 401. The client clears the session and
    // lands on /signin.
    await expect.poll(() => traffic.refreshes).toEqual([200, 401]);
    await expect(page).toHaveURL(/\/signin$/);
    expect((await persistedSession(page))?.isAuthenticated).toBeFalsy();
    // The API cleared the dead cookie.
    expect(await refreshCookie()).toBeUndefined();

    // Reuse detection revoked the whole family: even the legitimately rotated
    // cookie no longer refreshes.
    const res = await request.post(`${API_BASE}/auth/refresh`, {
      headers: { Cookie: `vaultly_refresh=${rotated.value}` },
    });
    expect(res.status()).toBe(401);
  });
});
