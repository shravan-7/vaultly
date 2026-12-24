import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import { apiToken, registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

const inDays = (n: number) => new Date(Date.now() + n * 86_400_000).toISOString();

/** Long lists against the live API: sorted, linked to, and found from anywhere. */
test("lists sort, keep their filters in the address and fit a phone", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme with quite a long workspace name");
  const vaultId = await seedVault(request, email, ws, "Production");
  const token = await apiToken(request, email);
  for (const [label, expiresAt] of [
    ["Bravo", inDays(5)],
    ["Alpha", null],
    ["Charlie", inDays(2)],
  ]) {
    const res = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
      headers: { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws },
      data: { type: "api_key", label, fields: { key: "k" }, expiresAt },
    });
    expect(res.status()).toBe(201);
  }
  await signInForFeatureTest(page, email);

  // Sorted, and still sorted after a reload.
  await page.goto(`/vaults/${vaultId}`);
  const rows = page.getByRole("region", { name: "Secrets", exact: true }).getByRole("listitem");
  await expect(rows.first()).toContainText("Charlie");
  await page.getByLabel("Sort secrets").selectOption("name");
  await expect(rows.first()).toContainText("Alpha");
  await expect(page).toHaveURL(/sort=name/);
  await page.reload();
  await expect(rows.first()).toContainText("Alpha");

  // The dashboard's count opens the secrets it counted, the next one first.
  await page.goto("/dashboard");
  await page.getByRole("link", { name: "2 expiring soon" }).click();
  await expect(page).toHaveURL(/\/vaults\/expiring$/);
  const expiring = page.getByRole("list", { name: "Expiring secrets" }).getByRole("listitem");
  await expect(expiring).toHaveCount(2);
  await expect(expiring.first()).toContainText("Charlie");
  await page.getByRole("button", { name: "Expired", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Nothing has expired" })).toBeVisible();

  // The audit log's filters survive a reload.
  await page.goto("/audit-log");
  await page.getByLabel("Action", { exact: true }).selectOption("vault.created");
  await expect(page).toHaveURL(/action=vault.created/);
  await page.reload();
  await expect(page.getByLabel("Action", { exact: true })).toHaveValue("vault.created");
  await expect(
    page.getByRole("region", { name: "Audit log entries" }).getByRole("listitem"),
  ).toHaveCount(1);

  // Settings pages are found by name.
  await page.keyboard.press("ControlOrMeta+k");
  await page.getByLabel("Search commands").fill("webhooks");
  await page.getByRole("option", { name: "Webhooks" }).click();
  await expect(page).toHaveURL(/\/settings\/webhooks$/);

  // On a phone nothing is wider than the screen.
  await page.setViewportSize({ width: 375, height: 800 });
  for (const [path, heading] of [
    ["/workspaces", "Workspaces"],
    ["/settings/members", "Members of Acme with quite a long workspace name"],
  ] as const) {
    await page.goto(path);
    await expect(page.getByRole("heading", { name: heading })).toBeVisible();
    await expect(
      page
        .locator("main")
        .locator("li, tr")
        .filter({ hasText: /Acme|owner/i })
        .first(),
    ).toBeVisible();
    const over = await page.evaluate(() => {
      const main = document.querySelector("main") ?? document.body;
      return Math.max(
        document.documentElement.scrollWidth - window.innerWidth,
        main.scrollWidth - main.clientWidth,
        ...[...main.querySelectorAll("table")].map(
          (t) => t.getBoundingClientRect().right - window.innerWidth,
        ),
      );
    });
    expect(over, `${path} is wider than the screen`).toBeLessThanOrEqual(0);
  }
});
