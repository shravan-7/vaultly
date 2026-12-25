import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  confirmItsYou,
  execE2eSql,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/** ADR-085 against the live API: what's deleted waits in the trash and comes back whole. */
test("a deleted secret and vault come back from the trash", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  const token = await apiToken(request, email);
  const res = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
    headers: { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws },
    data: { type: "api_key", label: "Mail key", fields: { key: "still-here" } },
  });
  expect(res.status()).toBe(201);
  await signInForFeatureTest(page, email);

  await page.goto("/trash");
  await expect(page.getByRole("heading", { name: "The trash is empty" })).toBeVisible();

  // The secret, from its page.
  await page.goto(`/vaults/${vaultId}`);
  await page.getByRole("link", { name: /Mail key/ }).click();
  await expect(page.getByRole("heading", { name: "Mail key", level: 1 })).toBeVisible();
  await page.getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("menuitem", { name: "Delete" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Move to trash" }).click();
  await page.getByRole("link", { name: /^Review/ }).click();
  await page.getByRole("link", { name: "Trash" }).click();
  const secrets = page.getByRole("list", { name: "Deleted secrets" });
  await expect(secrets).toContainText("in Production");
  await expect(secrets).toContainText("gone for good in 30 days");
  await secrets.getByRole("button", { name: "Restore Mail key" }).click();
  await expect(secrets).toBeHidden();

  // The vault, with that secret in it.
  await page.goto(`/vaults/${vaultId}`);
  await page.getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("menuitem", { name: "Delete vault" }).click();
  const confirm = page.getByRole("dialog", { name: "Delete Production?" });
  await expect(confirm).toContainText("restore it from the trash for 30 days");
  await confirm.getByRole("textbox").fill("Production");
  await confirm.getByRole("button", { name: "Delete vault" }).click();
  await expect(page).toHaveURL(/\/vaults$/);
  await page.getByRole("link", { name: /^Review/ }).click();
  await page.getByRole("link", { name: "Trash" }).click();
  const vaults = page.getByRole("list", { name: "Deleted vaults" });
  await expect(vaults).toContainText("1 secret");
  await vaults.getByRole("button", { name: "Restore Production" }).click();
  await expect(page.getByRole("heading", { name: "The trash is empty" })).toBeVisible();
  await page.goto(`/vaults/${vaultId}`);
  await page.getByRole("link", { name: /Mail key/ }).click();
  await page.getByRole("button", { name: "Reveal" }).click();
  await expect(page.getByText("still-here")).toBeVisible();
});

test("several come back at once, or go for good after a day", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const token = await apiToken(request, email);
  const headers = { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws };
  const ids: string[] = [];
  for (const [vault, label] of [
    ["Production", "Mail key"],
    ["Staging", "Map key"],
    ["Backups", "Tape key"],
  ] as const) {
    const vaultId = await seedVault(request, email, ws, vault);
    const res = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
      headers,
      data: { type: "api_key", label, fields: { key: "k" } },
    });
    const id = ((await res.json()) as { data: { id: string } }).data.id;
    ids.push(id);
    await request.delete(`${API_BASE}/vaults/${vaultId}/secrets/${id}`, { headers });
  }
  execE2eSql(`UPDATE secrets SET deleted_at = now() - interval '2 days' WHERE id = '${ids[0]}'`);
  await signInForFeatureTest(page, email);

  await page.goto("/trash");
  const secrets = page.getByRole("list", { name: "Deleted secrets" });
  await secrets.getByRole("checkbox", { name: "Select Map key" }).check();
  await secrets.getByRole("checkbox", { name: "Select Tape key" }).check();
  await expect(page.getByText("For good only after a day in the trash")).toBeVisible();
  await expect(page.getByRole("button", { name: "Delete for good" })).toBeDisabled();
  await page.getByRole("button", { name: "Restore selected" }).click();
  await expect(page.getByText("2 items are back.")).toBeVisible();
  await expect(secrets.getByRole("listitem")).toHaveCount(1);

  await page.getByLabel("Find in the trash").fill("nothing like it");
  await expect(page.getByText("Nothing in the trash matches.")).toBeVisible();
  await page.getByLabel("Find in the trash").fill("mail");
  await secrets.getByRole("checkbox", { name: "Select Mail key" }).check();
  await page.getByRole("button", { name: "Delete for good" }).click();
  const confirm = page.getByRole("dialog", { name: "Delete Mail key for good?" });
  await confirm.getByRole("textbox").fill("Mail key");
  await confirm.getByRole("button", { name: "Delete for good" }).click();
  await confirmItsYou(page, email);
  await expect(page.getByText("Mail key is gone.")).toBeVisible();
});
