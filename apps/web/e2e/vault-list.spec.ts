import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import { apiToken, registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

test("the vault list says what's expiring, sorts by it, and keeps pinned vaults first", async ({
  page,
  request,
}) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  await seedVault(request, email, ws, "Archive");
  await seedVault(request, email, ws, "Staging");
  const billing = await seedVault(request, email, ws, "Billing");
  const res = await request.post(`${API_BASE}/vaults/${billing}/secrets`, {
    headers: {
      Authorization: `Bearer ${await apiToken(request, email)}`,
      "X-Workspace-ID": ws,
    },
    data: {
      type: "password",
      label: "Card processor",
      fields: { password: "pw-12345678" },
      expiresAt: new Date(Date.now() + 3 * 86_400_000).toISOString(),
    },
  });
  expect(res.status(), await res.text()).toBe(201);

  await signInForFeatureTest(page, email);
  await page.goto("/vaults");
  const rows = page.getByRole("main").getByRole("listitem");
  await expect(rows).toHaveCount(3);
  await expect(rows.first()).toContainText("Archive");
  const row = rows.filter({ hasText: "Billing" });
  await expect(row).toContainText("1 expiring");
  await expect(row).toContainText("1 person");

  await page.getByRole("combobox", { name: "Sort vaults" }).selectOption("expiring");
  await expect(rows.first()).toContainText("Billing");
  await expect(page).toHaveURL(/sort=expiring/);

  const pin = page.getByRole("button", { name: "Pin Staging" });
  await pin.click();
  await expect(pin).toHaveAttribute("aria-pressed", "true");
  await expect(rows.first()).toContainText("Staging");
  await page.reload();
  await expect(rows.first()).toContainText("Staging");
});
