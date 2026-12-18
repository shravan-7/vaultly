import { expect, test, type Page } from "@playwright/test";
import { registerUser, signInForFeatureTest } from "./support";

/**
 * Security headers (Slice 7.1): a strict, per-request CSP on every page, no
 * framing, and the rest of the hardening headers, set by the web app itself.
 */

/** CSP violations the browser reports on the console. */
function cspViolations(page: Page): string[] {
  const seen: string[] = [];
  page.on("console", (msg) => {
    if (msg.type() === "error" && msg.text().includes("Content Security Policy")) {
      seen.push(msg.text());
    }
  });
  return seen;
}

function expectHardened(headers: Record<string, string>): string {
  const csp = headers["content-security-policy"] ?? "";
  expect(csp).toMatch(/script-src 'nonce-[A-Za-z0-9+/=]+' 'strict-dynamic'/);
  expect(csp).not.toMatch(/script-src[^;]*'unsafe-(inline|eval)'/);
  expect(csp).toContain("object-src 'none'");
  expect(csp).toContain("base-uri 'none'");
  expect(csp).toContain("form-action 'self'");
  expect(csp).toContain("frame-ancestors 'none'");
  expect(headers["x-frame-options"]).toBe("DENY");
  expect(headers["x-content-type-options"]).toBe("nosniff");
  expect(headers["referrer-policy"]).toBe("strict-origin-when-cross-origin");
  expect(headers["permissions-policy"]).toContain("camera=()");
  return csp;
}

test("public pages carry the headers, with a fresh nonce each time", async ({ page }) => {
  const violations = cspViolations(page);
  const nonces = new Set<string>();
  for (const path of ["/", "/signin", "/signup", "/share/not-a-real-token", "/no-such-page"]) {
    const res = await page.goto(path);
    if (!res) throw new Error(`no response for ${path}`);
    const nonce = /'nonce-([^']+)'/.exec(expectHardened(res.headers()))?.[1];
    expect(nonce, path).toBeTruthy();
    nonces.add(nonce ?? "");
  }
  expect(nonces.size).toBe(5);
  // The app's own scripts, the theme script among them, all ran.
  expect(violations).toEqual([]);
});

test("signed-in pages carry the headers and run under the policy", async ({ page, request }) => {
  const violations = cspViolations(page);
  const email = await registerUser(request);
  await signInForFeatureTest(page, email);
  for (const path of ["/dashboard", "/vaults", "/settings/profile"]) {
    const res = await page.goto(path);
    if (!res) throw new Error(`no response for ${path}`);
    expectHardened(res.headers());
    await expect(page.locator("#main")).toBeVisible();
  }
  expect(violations).toEqual([]);
});

test("an inline script without the nonce is refused", async ({ page }) => {
  const violations = cspViolations(page);
  // Stand in for an injection: rewrite the HTML on its way to the browser.
  await page.route("**/signin", async (route) => {
    const res = await route.fetch();
    const html = (await res.text()).replace(
      "</body>",
      "<script>window.__injected = true;</script></body>",
    );
    await route.fulfill({ response: res, body: html });
  });
  await page.goto("/signin");
  // The page itself still works: its own scripts carry the nonce.
  await expect(page.locator("#email")).toBeEditable();
  expect(
    await page.evaluate(() => (window as { __injected?: boolean }).__injected),
  ).toBeUndefined();
  expect(violations.length).toBeGreaterThan(0);
});

test("a signed-out visitor is sent to sign-in from /access", async ({ page }) => {
  await page.goto("/access");
  await expect(page).toHaveURL(/\/signin\?redirect=%2Faccess$/);
});
