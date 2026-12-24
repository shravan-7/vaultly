import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import { apiToken, registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

/** What a keyboard and a screen reader get, on the pages the web review found wanting. */
test("choices answer to arrow keys, errors belong to their fields, copying is said", async ({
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
    data: { type: "api_key", label: "Mail key", fields: { key: "k-123" } },
  });
  expect(res.status()).toBe(201);
  await signInForFeatureTest(page, email);

  // The counts are a list of links.
  await page.goto("/dashboard");
  const counts = page.getByRole("list", { name: "Counts" });
  await expect(counts.getByRole("listitem")).toHaveCount(5);
  await expect(counts.getByRole("link", { name: /Vaults/ })).toBeVisible();

  // The types are buttons, and a missing value is tied to its field.
  await page.goto(`/vaults/${vaultId}/secrets/new`);
  await page.getByRole("button", { name: /^API key/i }).click();
  await page.getByRole("button", { name: "Store secret" }).click();
  await expect(page.getByLabel("Label")).toHaveAccessibleDescription("Label is required");

  await page.goto(`/vaults/${vaultId}`);
  await page.getByRole("link", { name: /Mail key/ }).click();
  await page.getByRole("button", { name: "Reveal" }).click();
  await page.getByRole("button", { name: /^Copy/ }).first().click();
  await expect(page.getByRole("status").filter({ hasText: "Copied" })).toBeAttached();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe("k-123");

  // Arrow keys move between the choices of a group.
  await page.getByRole("button", { name: "Share" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByRole("radio", { name: "24 hours" }).click();
  await page.keyboard.press("ArrowRight");
  await expect(dialog.getByRole("radio", { name: "7 days" })).toBeChecked();
  await expect(dialog.getByRole("radio", { name: "7 days" })).toBeFocused();
});
