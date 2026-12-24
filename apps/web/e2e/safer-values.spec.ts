import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import { apiToken, registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

/** What happens to a value around the moment it's used (ADR-086). */

test("one field is copied without being shown, and leaves the clipboard", async ({
  page,
  request,
  context,
}) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  const token = await apiToken(request, email);
  const res = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
    headers: { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws },
    data: {
      type: "password",
      label: "Router",
      fields: { username: "admin", password: "pw-9f2c" },
    },
  });
  expect(res.status()).toBe(201);
  const id = ((await res.json()) as { data: { id: string } }).data.id;
  await signInForFeatureTest(page, email);
  await page.clock.install();
  await page.goto(`/vaults/${vaultId}/secrets/${id}`);

  await page.getByRole("button", { name: "Copy Password" }).click();
  const clipboard = () => page.evaluate(() => navigator.clipboard.readText());
  await expect.poll(clipboard).toBe("pw-9f2c");
  await expect(page.getByText("pw-9f2c")).toHaveCount(0);

  // Shown alone: the other fields stay hidden.
  await page.getByRole("button", { name: "Show Password" }).click();
  await expect(page.getByText("pw-9f2c")).toBeVisible();
  await expect(page.getByText("admin", { exact: true })).toHaveCount(0);

  await page.clock.runFor(61_000);
  await expect(page.getByText("pw-9f2c")).toHaveCount(0);
  await expect(page.getByText("Clipboard cleared", { exact: true })).toBeVisible();
  expect(await clipboard()).toBe("");

  // The log names the field, for the copy and for the look.
  await page.goto("/audit-log");
  const rows = page.getByRole("region", { name: "Audit log entries" }).getByRole("listitem");
  await expect(rows.filter({ hasText: "password only" })).toHaveCount(2);
});

test("a session nobody uses ends, and signing in comes back to the page", async ({
  page,
  request,
}) => {
  // The operator's setting; this API runs without it.
  await page.route("**/api/v1/instance", async (route) => {
    const answer = await route.fetch();
    const body = (await answer.json()) as { data: object };
    await route.fulfill({
      response: answer,
      json: { data: { ...body.data, idleSignOutMinutes: 15 } },
    });
  });
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  await signInForFeatureTest(page, email);
  await page.clock.install();
  // Something unsaved doesn't hold it up.
  await page.goto(`/vaults/${vaultId}/secrets/new`);
  await page.getByRole("button", { name: /^API key/i }).click();
  await page.getByLabel("Label").fill("Half done");

  await page.clock.runFor(14.5 * 60_000);
  await expect(page.getByText(/signed out within a minute/)).toBeVisible();
  await page.clock.runFor(60_000);
  await expect(
    page.getByText(/You were signed out because nobody was using Vaultly/),
  ).toBeVisible();
  expect(new URL(page.url()).searchParams.get("next")).toBe(`/vaults/${vaultId}/secrets/new`);

  // The session is over on the server too.
  await page.goto("/vaults");
  await expect(page).toHaveURL(/\/signin/);
});
