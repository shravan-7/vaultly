import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  grantVaultAccess,
  joinWorkspace,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/**
 * The dashboard (Slice 7.5) against the live stack: an admin and a viewer
 * of the same workspace each see only what their role and vault grants let
 * them see.
 */

async function seedSecret(
  request: APIRequestContext,
  owner: string,
  ws: string,
  vault: string,
  label: string,
): Promise<void> {
  const res = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
    data: {
      type: "password",
      label,
      fields: { password: "hunter2-hunter2" },
      expiresAt: new Date(Date.now() + 3 * 86_400_000).toISOString(),
    },
    headers: { Authorization: `Bearer ${await apiToken(request, owner)}`, "X-Workspace-ID": ws },
  });
  expect(res.status(), await res.text()).toBe(201);
}

/** The number under a gauge in the count strip. */
function gauge(page: Page, label: string) {
  return page
    .getByRole("list", { name: "Counts" })
    .locator("a", { has: page.getByText(label, { exact: true }) })
    .locator("span")
    .nth(1);
}

test("an admin and a viewer each see their own dashboard", async ({ browser, page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Dashboard Co");
  const production = await seedVault(request, owner, ws, "Production");
  const staging = await seedVault(request, owner, ws, "Staging");
  await seedSecret(request, owner, ws, production, "Prod DB");
  await seedSecret(request, owner, ws, staging, "Staging DB");
  const admin = await joinWorkspace(request, owner, ws, "admin");
  const viewer = await joinWorkspace(request, owner, ws, "viewer", { twoFactor: false });
  await grantVaultAccess(request, owner, ws, staging, viewer);
  const asked = await request.post(`${API_BASE}/access-requests`, {
    data: { vaultId: production },
    headers: { Authorization: `Bearer ${await apiToken(request, viewer)}`, "X-Workspace-ID": ws },
  });
  expect(asked.status(), await asked.text()).toBe(201);

  // The admin sees everything: both vaults' secrets, the queue, the ledger.
  await signInForFeatureTest(page, admin);
  await page.goto("/dashboard");
  await expect(gauge(page, "Vaults")).toHaveText("2");
  await expect(gauge(page, "Secrets")).toHaveText("2");
  await expect(gauge(page, "Requests to decide")).toHaveText("1");
  await expect(gauge(page, "Active share links")).toHaveText("0");
  await expect(gauge(page, "Expiring in 7 days")).toHaveText("2");
  const adminAttention = page.getByRole("region", { name: "Needs attention" });
  await expect(adminAttention.getByText("One access request")).toBeVisible();
  await expect(adminAttention.getByRole("link", { name: "Open the queue" })).toBeVisible();
  const adminExpiring = page.getByRole("region", { name: "Expiring soon" });
  await expect(adminExpiring.getByText("Prod DB")).toBeVisible();
  await expect(adminExpiring.getByText("Staging DB")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Recent activity" })).toBeVisible();

  // The viewer sees only Staging, their own request, no share links, no ledger.
  const context = await browser.newContext();
  const viewerPage = await context.newPage();
  await signInForFeatureTest(viewerPage, viewer);
  await viewerPage.goto("/dashboard");
  await expect(gauge(viewerPage, "Vaults")).toHaveText("2");
  await expect(gauge(viewerPage, "Secrets")).toHaveText("1");
  await expect(gauge(viewerPage, "My pending requests")).toHaveText("1");
  await expect(gauge(viewerPage, "Expiring in 7 days")).toHaveText("1");
  await expect(viewerPage.getByText("Active share links")).toHaveCount(0);
  const viewerAttention = viewerPage.getByRole("region", { name: "Needs attention" });
  await expect(viewerAttention.getByRole("link", { name: "See my requests" })).toBeVisible();
  const viewerExpiring = viewerPage.getByRole("region", { name: "Expiring soon" });
  await expect(viewerExpiring.getByText("Staging DB")).toBeVisible();
  await expect(viewerExpiring.getByText("Prod DB")).toHaveCount(0);
  await expect(viewerPage.getByRole("heading", { name: "Recent activity" })).toHaveCount(0);
  // Nothing failed to load: a viewer isn't asked for links it can't list.
  await expect(viewerPage.getByText(/Couldn.t load/)).toHaveCount(0);
  await context.close();
});

test("coming back to the dashboard shows counts changed elsewhere", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Fresh Counts Co");
  const vault = await seedVault(request, owner, ws, "Production");
  await signInForFeatureTest(page, owner);
  await page.goto("/dashboard");
  await expect(gauge(page, "Secrets")).toHaveText("0");

  // Added elsewhere, then back through the app (no reload): the count follows.
  await seedSecret(request, owner, ws, vault, "Fresh DB");
  await page.getByRole("link", { name: "Open vaults" }).first().click();
  await page.waitForURL("**/vaults");
  await page.goBack();
  await page.waitForURL("**/dashboard");
  await expect(gauge(page, "Secrets")).toHaveText("1");
});
