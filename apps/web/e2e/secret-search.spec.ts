import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
  toggleFilter,
} from "./support";

/**
 * Slice 5.4 against the live API: several filters at once, kept in the URL,
 * removable as chips, and ⌘K finding a secret in another vault.
 */
test("filter by two environments and a tag, remove a chip, then find a secret with ⌘K", async ({
  page,
  request,
}) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const production = await seedVault(request, email, ws, "Production");
  const tooling = await seedVault(request, email, ws, "Tooling");
  const headers = {
    Authorization: `Bearer ${await apiToken(request, email)}`,
    "X-Workspace-ID": ws,
  };
  const create = async (vault: string, label: string, environmentTag: string, tags: string[]) => {
    const res = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
      headers,
      data: { type: "password", label, environmentTag, tags, fields: { password: "pw-12345678" } },
    });
    expect(res.status(), await res.text()).toBe(201);
  };
  await create(production, "Billing prod", "production", ["billing"]);
  await create(production, "Billing staging", "staging", ["billing"]);
  await create(production, "Orders prod", "production", ["orders"]);
  await create(production, "Dev scratch", "development", ["billing"]);
  await create(tooling, "Grafana admin", "other", ["observability"]);

  await signInForFeatureTest(page, email);
  await page.goto(`/vaults/${production}`);
  const rows = page.getByRole("region", { name: "Secrets" }).getByRole("listitem");
  await expect(rows).toHaveCount(4);

  // Two environments (OR) and a tag (AND).
  await toggleFilter(page, "Production");
  await toggleFilter(page, "Staging");
  await expect(rows).toHaveCount(3);
  await page.getByRole("button", { name: "#billing", exact: true }).click();
  await expect(rows).toHaveCount(2);
  await expect(rows.filter({ hasText: "Billing prod" })).toHaveCount(1);
  await expect(rows.filter({ hasText: "Billing staging" })).toHaveCount(1);

  // The filters are in the URL, so a reload keeps them.
  await expect(page).toHaveURL(/environment=production/);
  await expect(page).toHaveURL(/tags=billing/);
  await page.reload();
  await expect(rows).toHaveCount(2);

  // Remove a chip: the list follows.
  await page.getByRole("button", { name: "Remove filter Staging" }).click();
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText("Billing prod");

  // Clear all, then match any of two tags.
  await page.getByRole("button", { name: "Clear all" }).click();
  await expect(rows).toHaveCount(4);
  await page.getByRole("button", { name: "#billing", exact: true }).click();
  await page.getByRole("button", { name: "#orders", exact: true }).click();
  await expect(rows).toHaveCount(0);
  await page.getByRole("radio", { name: "Match any tag" }).click();
  await expect(rows).toHaveCount(4);

  // "/" focuses the search box.
  await page.getByRole("button", { name: "Clear all" }).click();
  await page.locator("body").click({ position: { x: 5, y: 5 } });
  await page.keyboard.press("/");
  await expect(page.getByLabel("Search secrets")).toBeFocused();

  // ⌘K finds a secret in another vault and opens it.
  await page.keyboard.press("Escape");
  await page.keyboard.press("ControlOrMeta+k");
  await page.getByRole("combobox", { name: "Search commands" }).fill("grafana");
  const hit = page.getByRole("option", { name: /Grafana admin/ });
  await expect(hit).toContainText("Tooling");
  await hit.click();
  await expect(page).toHaveURL(new RegExp(`/vaults/${tooling}/secrets/[0-9a-f-]{36}$`));
  await expect(page.getByRole("heading", { name: "Grafana admin" })).toBeVisible();
});
