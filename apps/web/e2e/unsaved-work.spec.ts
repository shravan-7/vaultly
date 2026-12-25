import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  messages,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/**
 * What a person typed, or is shown once, isn't lost to a stray click; and
 * what's found doesn't depend on how many vaults there are.
 */

test("leaving a secret half typed asks first, whichever way out", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  await signInForFeatureTest(page, email);
  await page.goto(`/vaults/${vaultId}`);
  await page.getByRole("link", { name: "New secret" }).first().click();
  await page.getByRole("listitem").filter({ hasText: "API key" }).first().click();
  const label = page.getByLabel("Label");
  await label.fill("Half typed");

  const question = page.getByRole("dialog", { name: "Discard your changes?" });
  const stay = async () => {
    await expect(question).toBeVisible();
    await question.getByRole("button", { name: "Cancel" }).click();
    await expect(question).toBeHidden();
    await expect(page).toHaveURL(/\/secrets\/new$/);
    await expect(label).toHaveValue("Half typed");
  };

  await page.getByRole("link", { name: "Home", exact: true }).click();
  await stay();
  await page.evaluate(() => window.history.back());
  await stay();
  await page.evaluate(() => window.history.back());
  await stay();
  await page.getByRole("button", { name: "Change type" }).click();
  await stay();
  await page.keyboard.press("Control+k");
  await page.getByRole("combobox").fill("Dashboard");
  await page.keyboard.press("Enter");
  await stay();

  // Agreeing goes where Back would have gone: the vault.
  await page.evaluate(() => window.history.back());
  await question.getByRole("button", { name: "Discard changes" }).click();
  await expect(page).toHaveURL(new RegExp(`/vaults/${vaultId}$`));

  // With nothing typed, nothing is asked.
  await page.getByRole("link", { name: "New secret" }).first().click();
  await page.getByRole("listitem").filter({ hasText: "API key" }).first().click();
  await page.getByRole("link", { name: "Home", exact: true }).click();
  await expect(page).toHaveURL(/\/dashboard$/);
});

test("a new share link stays on screen until it's dismissed", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  const token = await apiToken(request, email);
  const res = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
    headers: { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws },
    data: { type: "secure_note", label: "Runbook", fields: { content: "hidden-note-text" } },
  });
  expect(res.status()).toBe(201);
  const id = ((await res.json()) as { data: { id: string } }).data.id;
  await signInForFeatureTest(page, email);

  // Editing shows a stored note only when asked.
  await page.goto(`/vaults/${vaultId}/secrets/${id}/edit`);
  await expect(page.getByLabel("Label")).toHaveValue("Runbook");
  await expect(page.getByText("hidden-note-text")).toHaveCount(0);
  await page.getByRole("button", { name: "Show Note" }).click();
  await expect(page.getByLabel("Note", { exact: true })).toHaveValue("hidden-note-text");

  await page.goto(`/vaults/${vaultId}/secrets/${id}`);
  await page.getByRole("button", { name: "Share", exact: true }).click();
  await page.getByRole("button", { name: "Create link" }).click();
  const ready = page.getByRole("dialog", { name: "Share link ready" });
  await expect(ready).toBeVisible();
  await page.mouse.click(5, 5);
  await page.keyboard.press("Escape");
  await expect(ready.getByLabel("Share link")).toBeVisible();
  await ready.getByRole("button", { name: "Done" }).click();
  await expect(ready).toBeHidden();
});

test("search and the access filter know every vault past the first page", async ({
  page,
  request,
}) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const token = await apiToken(request, email);
  const headers = { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws };
  const names = Array.from({ length: 101 }, (_, i) => `Client ${String(i + 1).padStart(3, "0")}`);
  names.push("Zebra");
  for (let i = 0; i < names.length; i += 10) {
    const made = await Promise.all(
      names
        .slice(i, i + 10)
        .map((name) => request.post(`${API_BASE}/vaults`, { headers, data: { name } })),
    );
    for (const res of made) expect(res.status()).toBe(201);
  }
  await signInForFeatureTest(page, email);
  await page.goto("/access");
  await expect(page.getByRole("option", { name: "Zebra" })).toBeAttached();

  await page.keyboard.press("Control+k");
  await page.getByRole("combobox").fill("zebra");
  await expect(page.getByRole("option", { name: /Zebra/ }).last()).toBeVisible();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("heading", { name: "Zebra" })).toBeVisible();
});

test("without a connection, Reveal says why nothing happens", async ({
  page,
  request,
  context,
}) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  const token = await apiToken(request, email);
  const res = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
    headers: { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws },
    data: { type: "api_key", label: "Mail key", fields: { key: "k" } },
  });
  const id = ((await res.json()) as { data: { id: string } }).data.id;
  await signInForFeatureTest(page, email);
  await page.goto(`/vaults/${vaultId}/secrets/${id}`);
  await expect(page.getByRole("button", { name: "Reveal" })).toBeVisible();
  await context.setOffline(true);
  await expect(page.getByText("You're offline.", { exact: false })).toBeVisible();
  await page.getByRole("button", { name: "Reveal" }).click();
  await expect(messages(page)).toContainText("Couldn't reach the server");
  await context.setOffline(false);
  await expect(page.getByText("You're offline.", { exact: false })).toBeHidden();
});

// A password manager, or someone quick, fills the page before its scripts run.
for (const [path, button] of [
  ["/signin", "Sign in"],
  ["/signup", "Create account"],
  ["/forgot-password", "Send reset link"],
] as const) {
  test(`what's typed on ${path} before the page is ready is kept`, async ({ page }) => {
    let ready = () => {};
    const held = new Promise<void>((resolve) => (ready = resolve));
    await page.route("**/_next/static/**/*.js*", async (route) => {
      await held;
      await route.continue();
    });
    await page.goto(path, { waitUntil: "commit" });
    await page.locator("#email").fill("early@typed");
    ready();
    await page.waitForLoadState("networkidle");
    await expect(page.locator("#email")).toHaveValue("early@typed");
    await page.getByRole("button", { name: button, exact: true }).click();
    await expect(page.getByText("Invalid email address")).toBeVisible();
  });
}

test("a form sent before the page is ready keeps the password out of the address", async ({
  page,
}) => {
  await page.route("**/_next/static/**/*.js*", (route) => route.abort());
  for (const path of ["/signin", "/signup"]) {
    await page.goto(path, { waitUntil: "commit" });
    await page.locator("#email").fill("someone@example.com");
    await page.locator("#password").fill("hunter2-hunter2");
    const sent = page.waitForRequest((r) => r.isNavigationRequest());
    await page.locator("#password").press("Enter");
    expect((await sent).url()).not.toContain("hunter2");
    // And the page is there to try again.
    await expect(page.locator("#password")).toBeVisible();
  }
});
