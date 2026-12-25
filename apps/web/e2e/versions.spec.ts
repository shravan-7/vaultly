import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import { apiToken, registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

/**
 * Slice 1.5 against the live API: version history on the secret page -
 * view an old version without restoring it, label it, restore it as a new
 * version.
 */
test("version history: view, label, restore", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");

  // A secret with three versions, made through the API.
  const token = await apiToken(request, email);
  const headers = { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws };
  const created = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
    headers,
    data: { type: "api_key", label: "Stripe key", fields: { key: "sk_first" } },
  });
  expect(created.status()).toBe(201);
  const secretId = ((await created.json()) as { data: { id: string } }).data.id;
  for (const key of ["sk_second", "sk_third"]) {
    const res = await request.patch(`${API_BASE}/vaults/${vaultId}/secrets/${secretId}`, {
      headers,
      data: { fields: { key } },
    });
    expect(res.status()).toBe(200);
  }

  await signInForFeatureTest(page, email);
  await page.goto(`/vaults/${vaultId}/secrets/${secretId}`);
  const history = page.getByRole("region", { name: "Version history" });
  const rows = history.getByRole("listitem");
  await expect(rows).toHaveCount(3);
  await expect(rows.first()).toContainText("Version 3");
  await expect(rows.first()).toContainText("Current");
  await expect(rows.first()).toContainText(email);

  // View v1 without restoring it.
  await page.getByRole("button", { name: "View version 1" }).click();
  const viewer = page.getByRole("dialog", { name: /^Version 1/ });
  await viewer.getByRole("button", { name: "Reveal this version" }).click();
  await expect(viewer.getByText("sk_first", { exact: true })).toBeVisible();
  await viewer.getByRole("button", { name: "Close" }).click();
  await expect(rows).toHaveCount(3);

  // Label v1, in place.
  await page.getByRole("button", { name: "Edit label of version 1" }).click();
  await page.getByLabel("Label of version 1").fill("pre-rotation");
  await page.getByLabel("Label of version 1").press("Enter");
  await expect(page.getByRole("listitem", { name: "Version 1" })).toContainText("pre-rotation");

  // Restore v1: becomes v4, current, with v1's values.
  await page.getByRole("button", { name: "Restore version 1" }).click();
  await page
    .getByRole("dialog", { name: "Restore version 1?" })
    .getByRole("button", { name: "Restore version" })
    .click();
  await expect(rows.first()).toContainText("restored from version 1");
  await expect(page.getByText("Its values are now version 4.")).toBeVisible();
  await expect(rows).toHaveCount(4);
  await expect(rows.first()).toContainText("Version 4");
  await expect(rows.first()).toContainText("Current");
  await expect(page.getByRole("listitem", { name: "Version 1" })).toContainText("pre-rotation");
  await expect(
    page.getByRole("button", { name: "Restore version 4" }),
    "the current version can't be restored",
  ).toHaveCount(0);

  await page.getByRole("button", { name: "Reveal", exact: true }).click();
  await expect(page.getByText("sk_first", { exact: true })).toBeVisible();
});
