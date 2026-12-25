import { expect, test, type APIRequestContext } from "@playwright/test";
import { API_BASE } from "./env";
import { apiToken, registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

/** Moving, copying and changing many secrets (ADR-088). */

async function seedSecret(
  request: APIRequestContext,
  owner: string,
  ws: string,
  vault: string,
  label: string,
): Promise<string> {
  const res = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
    data: { type: "password", label, fields: { password: `value-of-${label}` } },
    headers: { Authorization: `Bearer ${await apiToken(request, owner)}`, "X-Workspace-ID": ws },
  });
  expect(res.status(), await res.text()).toBe(201);
  return ((await res.json()) as { data: { id: string } }).data.id;
}

test("ticked secrets are tagged, deleted and restored together", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Bulk Co");
  const vault = await seedVault(request, owner, ws, "Production");
  for (const label of ["One", "Two", "Three"]) await seedSecret(request, owner, ws, vault, label);
  await signInForFeatureTest(page, owner);
  await page.goto(`/vaults/${vault}`);

  const bar = page.getByRole("group", { name: "Selected secrets" });
  await page.getByLabel("Select One").check();
  await page.getByLabel("Select Two").check();
  await expect(bar).toContainText("2 selected");
  await bar.getByRole("button", { name: "Tags" }).click();
  // Named: the toast that follows is a dialog to screen readers too.
  const tags = page.getByRole("dialog", { name: "Tags on 2 secrets" });
  await tags.getByLabel("Add").fill("team-a");
  await tags.getByLabel("Add").press("Enter");
  await tags.getByRole("button", { name: "Save tags" }).click();
  await expect(tags).toHaveCount(0);
  await expect(bar).toHaveCount(0);
  await expect(page.getByRole("button", { name: /team-a/ })).toHaveCount(2);

  await page.getByLabel("Select all shown").check();
  await expect(bar).toContainText("3 selected");
  await page.getByLabel("Select Three").uncheck();
  await bar.getByRole("button", { name: "Delete" }).click();
  await page.getByRole("button", { name: "Move to trash" }).click();
  await expect(page.getByRole("link", { name: "One", exact: true })).toHaveCount(0);
  await expect(page.getByRole("link", { name: "Three", exact: true })).toBeVisible();

  await page.goto(`/vaults/${vault}?status=trashed`);
  await page.getByLabel("Select all shown").check();
  await bar.getByRole("button", { name: "Restore" }).click();
  await expect(page.getByText("No secrets match these filters.")).toBeVisible();
  await page.goto(`/vaults/${vault}`);
  await expect(page.getByRole("link", { name: "One", exact: true })).toBeVisible();
});

test("secrets of two vaults are ticked and moved together", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Tidy Co");
  const [one, two, to] = [
    await seedVault(request, owner, ws, "Old laptop"),
    await seedVault(request, owner, ws, "Old server"),
    await seedVault(request, owner, ws, "Production"),
  ];
  await seedSecret(request, owner, ws, one, "Wifi");
  await seedSecret(request, owner, ws, two, "Root login");
  await seedSecret(request, owner, ws, to, "Billing");
  await signInForFeatureTest(page, owner);
  await page.goto("/secrets");

  await page.getByLabel("Select all shown").check();
  const bar = page.getByRole("group", { name: "Selected secrets" });
  await expect(bar).toContainText("3 selected");
  await bar.getByRole("button", { name: "Move or copy" }).click();
  const dialog = page.getByRole("dialog", { name: "Move or copy" });
  await dialog.getByLabel("To vault").selectOption({ label: "Production" });
  await dialog.getByRole("button", { name: "Move", exact: true }).click();
  await expect(page.getByText("Moved to Production")).toBeVisible();
  await expect(bar).toHaveCount(0);

  await page.goto(`/vaults/${to}`);
  for (const label of ["Wifi", "Root login", "Billing"]) {
    await expect(page.getByRole("link", { name: label, exact: true })).toBeVisible();
  }
});

test("a moved secret is found from its old address; a copy is its own", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Movers");
  const from = await seedVault(request, owner, ws, "Production");
  const to = await seedVault(request, owner, ws, "Staging");
  const secret = await seedSecret(request, owner, ws, from, "Deploy key");
  await signInForFeatureTest(page, owner);
  const old = `/vaults/${from}/secrets/${secret}`;
  await page.goto(old);

  await page.getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("menuitem", { name: "Move or copy" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("To vault").selectOption("Staging");
  await dialog.getByRole("button", { name: "Move", exact: true }).click();
  await page.waitForURL(`**/vaults/${to}/secrets/${secret}`);
  await page.goto(old);
  await page.waitForURL(`**/vaults/${to}/secrets/${secret}`);

  await page.getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("menuitem", { name: "Move or copy" }).click();
  await dialog.getByLabel("Copy").check();
  await dialog.getByLabel("To vault").selectOption("Production");
  await dialog.getByRole("button", { name: "Copy", exact: true }).click();
  await page.waitForURL(new RegExp(`/vaults/${from}/secrets/(?!${secret})`));
  await page.getByRole("button", { name: "Reveal" }).click();
  await expect(page.getByText("value-of-Deploy key")).toBeVisible();
});
