import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  confirmItsYou,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/**
 * Slice 8.1 against the live stack: an owner creates a service account,
 * mints it a token (shown once), grants it a vault, and the token reads
 * that vault's secret, one field of it, and nothing after it's revoked.
 */
test("an owner creates a service account whose token reads only what it's granted", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Robots Co");
  const vault = await seedVault(request, owner, ws, "Deploy");
  const created = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
    data: {
      type: "password",
      label: "Deploy DB",
      fields: { username: "deployer", password: "hunter2-hunter2" },
    },
    headers: { Authorization: `Bearer ${await apiToken(request, owner)}`, "X-Workspace-ID": ws },
  });
  expect(created.status(), await created.text()).toBe(201);
  const secret = ((await created.json()) as { data: { id: string } }).data.id;

  // Settings lists the section for the owner; a new account opens on its page.
  await signInForFeatureTest(page, owner);
  await page.goto("/settings/profile");
  await page.getByRole("link", { name: "Service accounts" }).click();
  await expect(page.getByText("No service accounts")).toBeVisible();
  await page.getByRole("button", { name: "New service account" }).click();
  const create = page.getByRole("dialog");
  await create.getByLabel("Name").fill("CI deploy");
  await create.getByLabel("Role").selectOption("reader");
  await create.getByRole("button", { name: "Create" }).click();
  await page.waitForURL("**/settings/service-accounts/*");
  // Exact: the toast that says it was created is a heading too.
  await expect(page.getByRole("heading", { name: "CI deploy", exact: true })).toBeVisible();
  await expect(page.getByText(/can't open any vault yet/)).toBeVisible();

  // A token needs a recent "Confirm it's you"; its value is shown once.
  await page.getByRole("button", { name: "New token" }).click();
  const mint = page.getByRole("dialog");
  await mint.getByLabel("Name").fill("GitHub Actions");
  await mint.getByLabel("Expires").selectOption("30");
  await mint.getByRole("button", { name: "Create token" }).click();
  await confirmItsYou(page, owner);
  const shown = page.getByRole("dialog", { name: "Token created" });
  const token = (await shown.getByLabel("Token", { exact: true }).textContent())?.trim() ?? "";
  expect(token).toMatch(/^vlt_[A-Za-z0-9_-]{43}$/);
  await shown.getByRole("button", { name: "Done" }).click();
  const row = page.getByRole("row").filter({ hasText: "GitHub Actions" });
  await expect(row).toContainText(token.slice(0, 12));
  await expect(page.getByText(token)).toHaveCount(0);

  // Without a grant, the token can't open the vault.
  const bearer = { Authorization: `Bearer ${token}` };
  const before = await request.get(`${API_BASE}/vaults/${vault}/secrets/${secret}`, {
    headers: bearer,
  });
  expect(before.status()).toBe(403);

  // The owner grants it the vault from the vault's Access panel.
  await page.goto(`/vaults/${vault}?tab=access`);
  const panel = page.getByRole("region", { name: "Access" });
  await panel.getByRole("button", { name: "Grant access" }).click();
  const grant = page.getByRole("dialog");
  await grant.getByRole("checkbox", { name: /CI deploy/ }).check();
  await grant.getByRole("button", { name: "Grant access" }).click();
  await expect(page.getByText("Access granted")).toBeVisible();
  await expect(panel.getByRole("listitem").filter({ hasText: "CI deploy" })).toContainText(
    "service account",
  );

  // The account's page lists it, and can take it back and give it again.
  await page.goto("/settings/service-accounts");
  await page.getByRole("link", { name: "CI deploy" }).click();
  const vaults = page.getByRole("list", { name: "Vaults it can open" });
  await vaults.getByRole("button", { name: /^Revoke/ }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Revoke access" }).click();
  await expect(page.getByText(/can't open any vault yet/)).toBeVisible();
  await page.getByRole("button", { name: "Grant access" }).click();
  await grant.getByRole("checkbox").first().check();
  await grant.getByRole("button", { name: "Grant access" }).click();
  await expect(vaults.getByRole("listitem")).toHaveCount(1);

  // Now it reads the secret, or one field of it.
  const field = await request.get(`${API_BASE}/vaults/${vault}/secrets/${secret}?field=password`, {
    headers: bearer,
  });
  expect(field.status(), await field.text()).toBe(200);
  const body = await field.text();
  expect(body).toContain("hunter2-hunter2");
  expect(body).not.toContain("deployer");

  // A reader writes nothing.
  const write = await request.patch(`${API_BASE}/vaults/${vault}/secrets/${secret}`, {
    data: { label: "Renamed" },
    headers: bearer,
  });
  expect(write.status()).toBe(403);

  // Revoked, it stops at once.
  await page.goto("/settings/service-accounts");
  await page.getByRole("link", { name: "CI deploy" }).click();
  await page.getByRole("button", { name: "Revoke GitHub Actions" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Revoke" }).click();
  await expect(page.getByText("GitHub Actions revoked")).toBeVisible();
  const after = await request.get(`${API_BASE}/vaults/${vault}/secrets/${secret}`, {
    headers: bearer,
  });
  expect(after.status()).toBe(401);
});
