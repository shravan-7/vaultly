import { expect, test, type Page } from "@playwright/test";
import { registerUser, signInForFeatureTest } from "./support";
import { E2E_SOURCE_URL } from "./env";

/**
 * The security headers (Slice 7.1) and what else the web server answers
 * (Caddyfile, ADR-104): a strict CSP on every page, and no page where a file
 * was asked for.
 */

async function cspViolations(page: Page): Promise<string[]> {
  const seen: string[] = [];
  await page.exposeFunction("reportViolation", (what: string) => void seen.push(what));
  await page.addInitScript(() => {
    const { reportViolation } = window as unknown as { reportViolation: (what: string) => void };
    document.addEventListener("securitypolicyviolation", (e) =>
      reportViolation(`${e.violatedDirective} ${e.blockedURI} ${e.sourceFile}:${e.lineNumber}`),
    );
  });
  return seen;
}

function expectHardened(headers: Record<string, string>) {
  const csp = headers["content-security-policy"] ?? "";
  expect(csp).toContain("script-src 'self';");
  expect(csp).toContain("style-src 'self';");
  expect(csp).not.toContain("unsafe");
  for (const rule of ["object-src", "base-uri", "frame-ancestors"])
    expect(csp).toContain(`${rule} 'none'`);
  expect(csp).toContain("form-action 'self'");
  expect(headers["x-frame-options"]).toBe("DENY");
  expect(headers["x-content-type-options"]).toBe("nosniff");
  expect(headers["referrer-policy"]).toBe("strict-origin-when-cross-origin");
  expect(headers["permissions-policy"]).toContain("camera=()");
}

test("every page carries the headers and runs under the policy", async ({ page, request }) => {
  const violations = await cspViolations(page);
  const first = await page.goto("/signin");
  expectHardened(first?.headers() ?? {});
  await expect(page.locator("#email")).toBeEditable();
  await signInForFeatureTest(page, await registerUser(request));
  for (const path of ["/dashboard", "/vaults", "/settings/profile"]) {
    const res = await page.goto(path);
    expectHardened(res?.headers() ?? {});
    await expect(page.locator("#main")).toBeVisible();
  }
  // Menus and dialogs position themselves with styles set from script.
  await page.goto("/vaults");
  await expect(page.locator("#main")).toBeVisible();
  await page.keyboard.press("ControlOrMeta+k");
  await expect(page.getByRole("dialog")).toBeVisible();
  expect(violations).toEqual([]);
});

test("an inline script is refused", async ({ page }) => {
  const violations = await cspViolations(page);
  await page.route("**/signin", async (route) => {
    // Playwright can't unpack zstd, which Firefox asks for.
    const headers = { ...route.request().headers(), "accept-encoding": "identity" };
    const res = await route.fetch({ headers });
    const html = (await res.text()).replace(
      "</body>",
      "<script>window.__injected = true;</script></body>",
    );
    await route.fulfill({ response: res, body: html });
  });
  await page.goto("/signin");
  await expect(page.locator("#email")).toBeEditable();
  expect(
    await page.evaluate(() => (window as { __injected?: boolean }).__injected),
  ).toBeUndefined();
  await expect.poll(() => violations.length).toBeGreaterThan(0);
});

test("signed out, an app page asks to sign in and comes back", async ({ page, request }) => {
  const email = await registerUser(request);
  await page.goto("/vaults?sort=name");
  await expect(page).toHaveURL(/\/signin\?next=%2Fvaults%3Fsort%3Dname$/);
  await expect(page.locator("#email")).toBeEditable();
  await signInForFeatureTest(page, email);
  // Signed in, the sign-in page goes on.
  await page.goto("/signin");
  await expect(page).toHaveURL(/\/dashboard$/);
});

test("what follows a # goes nowhere", async ({ page, request }) => {
  await page.goto("/vaults#not-a-real-token");
  await expect(page).toHaveURL(/\/signin\?next=%2Fvaults$/);
  // A link's token is in the address of these.
  for (const path of ["/share", "/share/old", "/send", "/invite", "/reset-password"])
    expect((await request.get(path)).headers()["referrer-policy"], path).toBe("no-referrer");
});

test("an address that leads nowhere says so", async ({ page }) => {
  await page.goto("/no-such-page");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText(
    "Nothing is kept at this address.",
  );
});

test("a missing file is a 404, never the page", async ({ request }) => {
  const gone = await request.get("/assets/from-the-last-version.js");
  expect(gone.status()).toBe(404);
  expect(await gone.text()).not.toContain("<html");
  const page = await request.get("/vaults/anything");
  expect(page.status()).toBe(200);
  expect(page.headers()["cache-control"]).toBe("no-cache");
});

test("the source link is the operator's, read when the server runs", async ({ page }) => {
  await page.goto("/signin");
  await expect(page.getByRole("link", { name: "Source code" })).toHaveAttribute(
    "href",
    E2E_SOURCE_URL,
  );
});
