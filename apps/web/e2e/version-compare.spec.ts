import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import { apiToken, registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

/**
 * Slice 5.6 against the live API: edit a secret twice, compare v1 with v3
 * (masked, then revealed), find a version by label, then restore v1 after
 * seeing what it would change.
 */
test("compare v1 with v3, then restore v1 after the preview", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  const headers = {
    Authorization: `Bearer ${await apiToken(request, email)}`,
    "X-Workspace-ID": ws,
  };
  const created = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
    headers,
    data: {
      type: "password",
      label: "Billing portal",
      fields: { username: "ada", password: "first-password-1" },
    },
  });
  expect(created.status(), await created.text()).toBe(201);
  const secretId = ((await created.json()) as { data: { id: string } }).data.id;
  for (const fields of [
    { username: "ada", password: "second-password-2" },
    { password: "third-password-3", notes: "rotated twice" },
    // Enough of them that the history can be searched.
    { password: "fourth-password-4", notes: "rotated twice" },
    { password: "fifth-password-5", notes: "rotated twice" },
    { password: "sixth-password-6", notes: "rotated twice" },
  ]) {
    const res = await request.patch(`${API_BASE}/vaults/${vaultId}/secrets/${secretId}`, {
      headers,
      data: { fields },
    });
    expect(res.status(), await res.text()).toBe(200);
  }

  await signInForFeatureTest(page, email);
  await page.goto(`/vaults/${vaultId}/secrets/${secretId}`);
  const history = page.getByRole("region", { name: "Version history" });
  const rows = history.getByRole("listitem");
  await expect(rows).toHaveCount(6);

  // Compare v1 with v3: the changes show, the values don't.
  await page.getByRole("checkbox", { name: "Select version 1 to compare" }).check();
  await page.getByRole("checkbox", { name: "Select version 3 to compare" }).check();
  await page.getByRole("button", { name: "Compare v1 and v3" }).click();
  const dialog = page.getByRole("dialog", { name: "Compare v1 and v3" });
  const table = dialog.getByRole("table", { name: "Field changes" });
  await expect(table.getByRole("row", { name: /Password.*changed/ })).toBeVisible();
  await expect(table.getByRole("row", { name: /Username.*removed/ })).toBeVisible();
  await expect(table.getByRole("row", { name: /Notes.*added/ })).toBeVisible();
  await expect(dialog.getByText("first-password-1")).toHaveCount(0);
  await expect(dialog.getByText("third-password-3")).toHaveCount(0);

  // Reveal on request.
  await dialog.getByRole("button", { name: "Reveal values" }).click();
  await expect(dialog.getByText("first-password-1", { exact: true })).toBeVisible();
  await expect(dialog.getByText("third-password-3", { exact: true })).toBeVisible();
  await dialog.getByRole("button", { name: "Close" }).click();

  // Escape cancels an edit in place.
  await page.getByRole("button", { name: "Edit label of version 2" }).click();
  await page.getByLabel("Label of version 2").fill("never saved");
  await page.getByLabel("Label of version 2").press("Escape");
  await expect(page.getByRole("listitem", { name: "Version 2" })).not.toContainText("never saved");

  // Find a version by label.
  await page.getByRole("button", { name: "Edit label of version 1" }).click();
  await page.getByLabel("Label of version 1").fill("pre-rotation");
  await page.getByLabel("Label of version 1").press("Enter");
  await expect(page.getByRole("listitem", { name: "Version 1" })).toContainText("pre-rotation");
  await history.getByLabel("Label", { exact: true }).fill("rotation");
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText("Version 1");
  await history.getByRole("button", { name: "Clear" }).click();
  await expect(rows).toHaveCount(6);

  // The preview names the fields a restore would change; then restore.
  await page.getByRole("button", { name: "Restore version 1" }).click();
  const confirm = page.getByRole("dialog", { name: "Restore version 1?" });
  const changes = confirm.getByRole("list", { name: "Fields that would change" });
  await expect(changes).toContainText("Password");
  await expect(changes).toContainText("Username");
  await expect(changes).toContainText("Notes");
  await expect(confirm.getByText("first-password-1")).toHaveCount(0);
  await confirm.getByRole("button", { name: "Restore version" }).click();
  await expect(page.getByText("Its values are now version 7.")).toBeVisible();
  await expect(rows.first()).toContainText("Version 7");
  await expect(rows.first()).toContainText("restored from version 1");
});
