import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  execE2eSql,
  readEmail,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/**
 * Slice 5.3 against the live stack: a secret whose expiry moves into the
 * 7-day window shows the amber banner, the expiry job (run every few seconds
 * here) emails the workspace owner, and extending clears the banner.
 *
 * The date is moved by SQL: the app marks an expiry set less than 7 days
 * away as already warned, so only the database can make a secret
 * "newly expiring".
 */
test("an expiring secret shows a banner, is warned of by email, and extending clears it", async ({
  page,
  request,
}) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Expiry Co");
  const vaultId = await seedVault(request, email, ws, "Production");
  const token = await apiToken(request, email);
  const created = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
    headers: { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws },
    data: {
      type: "password",
      label: "Billing portal login",
      fields: { password: "rotate-me-soon" },
      expiresAt: new Date(Date.now() + 30 * 86_400_000).toISOString(),
    },
  });
  expect(created.status(), await created.text()).toBe(201);
  const secretId = ((await created.json()) as { data: { id: string } }).data.id;

  // Time passes: the expiry is now three days away, and nobody has been told.
  execE2eSql(
    `UPDATE secrets SET expires_at = now() + interval '3 days' WHERE id = '${secretId}' AND workspace_id = '${ws}'`,
  );

  // The job warns the owner. The email names the vault and workspace, not the secret.
  const mail = await readEmail(request, email, "A secret in Vaultly expires soon");
  expect(mail).toContain('"Production"');
  expect(mail).toContain('"Expiry Co"');
  expect(mail).not.toContain("Billing portal login");
  expect(mail).toContain(`/vaults/${vaultId}/secrets/${secretId}`);

  // The page shows the banner; extending clears it.
  await signInForFeatureTest(page, email);
  await page.goto(`/vaults/${vaultId}/secrets/${secretId}`);
  const banner = page.getByRole("status").filter({ hasText: /^Expires on/ });
  await expect(banner).toBeVisible();

  // The list flags it, and the filter finds it.
  await page.goto(`/vaults/${vaultId}`);
  await expect(page.getByText(/^Expires in \d+ days?$/)).toBeVisible();
  await page.getByLabel("Filter by status").selectOption("expiring");
  await expect(page.getByRole("link", { name: /Billing portal login/ })).toBeVisible();

  // The dashboard card lists it too.
  await page.goto("/dashboard");
  await expect(
    page.getByRole("region", { name: "Expiring soon" }).getByText("Billing portal login"),
  ).toBeVisible();

  await page.goto(`/vaults/${vaultId}/secrets/${secretId}`);
  await banner.getByRole("button", { name: "Extend" }).click();
  await page
    .getByRole("dialog", { name: "Extend expiry" })
    .getByRole("button", { name: "30 days" })
    .click();
  await expect(banner).toBeHidden();
});
