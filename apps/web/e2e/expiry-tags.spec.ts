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
 * Slice 1.6 against the live API: expiry dates, expired status and banner,
 * status / tag / environment filters with the active-filters bar, and tag
 * autocomplete.
 */
test("expiry, filters and tag autocomplete", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  const token = await apiToken(request, email);
  const headers = { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws };
  const create = async (data: object) => {
    const res = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, { headers, data });
    expect(res.status(), await res.text()).toBe(201);
    return ((await res.json()) as { data: { id: string } }).data.id;
  };

  // One secret about to expire (the server marks it expired the moment its
  // date passes), two that don't.
  const soon = new Date(Date.now() + 3_000).toISOString();
  const expiringId = await create({
    type: "api_key",
    label: "Old Stripe key",
    tags: ["billing"],
    environmentTag: "production",
    expiresAt: soon,
    fields: { key: "sk_old" },
  });
  await create({
    type: "api_key",
    label: "New Stripe key",
    tags: ["billing", "rotated"],
    environmentTag: "production",
    fields: { key: "sk_new" },
  });
  await create({
    type: "password",
    label: "Staging admin",
    environmentTag: "staging",
    fields: { password: "p" },
  });
  await page.waitForTimeout(3_500);

  await signInForFeatureTest(page, email);
  await page.goto(`/vaults/${vaultId}`);
  const rows = page.getByRole("region", { name: "Secrets" }).getByRole("listitem");
  await expect(rows).toHaveCount(3);
  await expect(rows.filter({ hasText: "Old Stripe key" })).toContainText("expired");

  // Status filter.
  await toggleFilter(page, "Expired");
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText("Old Stripe key");
  await toggleFilter(page, "Expired");
  await toggleFilter(page, "Active");
  await expect(rows).toHaveCount(2);

  // Combine with a tag chip and an environment; the active-filters bar lists
  // them; Clear all resets.
  await page.getByRole("button", { name: "Filter by tag rotated" }).click();
  await expect(rows).toHaveCount(1);
  const bar = page
    .getByRole("group", { name: "Active filters" })
    .or(page.getByLabel("Active filters"));
  await expect(bar).toContainText("Active");
  await expect(bar).toContainText("#rotated");
  await toggleFilter(page, "Staging");
  await expect(page.getByText("No secrets match these filters.")).toBeVisible();
  await bar.getByRole("button", { name: "Clear all" }).click();
  await expect(rows).toHaveCount(3);
  // The filters are in the address too, and it changes after the list does:
  // leaving before that is two navigations at once, an error in WebKit.
  await expect(page).toHaveURL(new RegExp(`/vaults/${vaultId}$`));

  // The expired secret's page carries the banner and stays readable.
  await page.goto(`/vaults/${vaultId}/secrets/${expiringId}`);
  await expect(page.getByText(/This secret expired on/)).toBeVisible();
  await page.getByRole("button", { name: "Reveal" }).click();
  await expect(page.getByText("sk_old", { exact: true })).toBeVisible();

  // Setting a new date in the editor re-opens it.
  await page.getByRole("link", { name: "Edit" }).click();
  const inAWeek = new Date(Date.now() + 7 * 86_400_000);
  const pad = (n: number) => String(n).padStart(2, "0");
  await page
    .getByLabel(/^Expires/)
    .fill(`${inAWeek.getFullYear()}-${pad(inAWeek.getMonth() + 1)}-${pad(inAWeek.getDate())}`);
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText(/This secret expired on/)).toHaveCount(0);
  await expect(page.getByText(/^Expires$/)).toBeVisible();

  // Tag autocomplete offers the workspace's existing tags.
  await page.goto(`/vaults/${vaultId}/secrets/new`);
  await page.getByRole("listitem").filter({ hasText: "Password" }).first().click();
  await page.getByLabel("Label").fill("Billing portal");
  await page.getByLabel("Tags").fill("bil");
  await page.getByLabel("Tag suggestions").getByRole("button", { name: "billing" }).click();
  await page.getByLabel(/^Password/).fill("pw");
  await page.getByRole("button", { name: "Store secret" }).click();
  await page.waitForURL(/\/secrets\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("region", { name: "Details" })).toContainText("billing");
});
