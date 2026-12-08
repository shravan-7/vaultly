import { readFile } from "node:fs/promises";
import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  PASSWORD,
  apiToken,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/**
 * Slice 1.7 against the live API: opening a secret in the UI is recorded;
 * the ledger lists entries newest first with actor, action and resource;
 * filters narrow it; the CSV export downloads the filtered ledger.
 */
test("audit log records openings and changes, filters and exports", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  const token = await apiToken(request, email);
  const created = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
    headers: { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws },
    data: { type: "api_key", label: "Stripe key", fields: { key: "sk_audit_value" } },
  });
  expect(created.status()).toBe(201);
  const secretId = ((await created.json()) as { data: { id: string } }).data.id;

  await signInForFeatureTest(page, email);

  // Open the secret in the UI: that opening is recorded.
  await page.goto(`/vaults/${vaultId}/secrets/${secretId}`);
  await page.getByRole("button", { name: "Reveal" }).click();
  await expect(page.getByText("sk_audit_value", { exact: true })).toBeVisible();

  await page.goto("/audit-log");
  const table = page.getByRole("table", { name: "Audit log entries" });
  const rows = table.getByRole("row");
  await expect(rows).toHaveCount(5); // header + viewed, created, vault.created, workspace.created
  await expect(rows.nth(1)).toContainText("secret.viewed");
  await expect(rows.nth(1)).toContainText(email);
  await expect(rows.nth(1)).toContainText("Stripe key");
  await expect(rows.nth(1)).toContainText("opened v1");
  await expect(rows.nth(2)).toContainText("secret.created");
  await expect(page.getByText("sk_audit_value")).toHaveCount(0);

  // The resource links back to the secret.
  await expect(rows.nth(1).getByRole("link", { name: "Stripe key" })).toHaveAttribute(
    "href",
    `/vaults/${vaultId}/secrets/${secretId}`,
  );

  // Filters.
  await page.getByLabel("Action").selectOption("secret.viewed");
  await expect(rows).toHaveCount(2);
  await page.getByLabel("Action").selectOption("");
  await page.getByLabel("Resource").selectOption("vault");
  await expect(rows).toHaveCount(2);
  await expect(rows.nth(1)).toContainText("vault.created");
  await page.getByRole("button", { name: "Clear" }).click();
  await expect(rows).toHaveCount(5);

  // Export: the filtered ledger as CSV.
  await page.getByLabel("Resource").selectOption("secret");
  const downloading = page.waitForEvent("download");
  await page.getByRole("button", { name: "Export CSV" }).click();
  // Exports ask to confirm it's you first (Slice 4.4).
  const reverify = page.getByRole("dialog", { name: "Confirm it's you" });
  await reverify.getByLabel("Your password").fill(PASSWORD);
  await reverify.getByRole("button", { name: "Confirm" }).click();
  const download = await downloading;
  expect(download.suggestedFilename()).toMatch(/^audit-log-\d{4}-\d{2}-\d{2}\.csv$/);
  const csv = await readFile((await download.path()) ?? "", "utf8");
  const lines = csv.trim().split("\n");
  expect(lines[0]).toContain("time,actor,action");
  expect(lines).toHaveLength(3);
  expect(csv).toContain("secret.viewed");
  expect(csv).not.toContain("vault.created");
  expect(csv).not.toContain("sk_audit_value");
});
