import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  joinWorkspace,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
  verifyByEmail,
} from "./support";

/**
 * Slice 3.1 against the live stack: members open only the vaults they've
 * been granted. An admin grants and revokes access from the vault's Access
 * panel, and the member sees it on their next request.
 */
test("an admin grants a member a vault, then revokes it and the member is locked out", async ({
  page,
  browser,
  request,
}) => {
  const owner = await registerUser(request);
  await verifyByEmail(request, owner);
  const ws = await seedWorkspace(request, owner, "Access Co");
  const vault = await seedVault(request, owner, ws, "Production");
  const secret = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
    data: { type: "password", label: "Prod DB", fields: { password: "hunter2-hunter2" } },
    headers: { Authorization: `Bearer ${await apiToken(request, owner)}`, "X-Workspace-ID": ws },
  });
  expect(secret.status(), await secret.text()).toBe(201);
  const admin = await joinWorkspace(request, owner, ws, "admin");
  const member = await joinWorkspace(request, owner, ws, "member");

  // Without a grant, the member sees the vault by name only.
  const context = await browser.newContext();
  const memberPage = await context.newPage();
  await signInForFeatureTest(memberPage, member);
  await memberPage.goto("/vaults");
  await expect(memberPage.getByRole("link", { name: "Production: no access" })).toBeVisible();
  await memberPage.goto(`/vaults/${vault}`);
  await expect(memberPage.getByText("You don't have access to Production")).toBeVisible();

  // The admin grants them access for a day.
  await signInForFeatureTest(page, admin);
  await page.goto(`/vaults/${vault}`);
  const panel = page.getByRole("region", { name: "Access" });
  await expect(panel.getByText("Full access")).toHaveCount(2); // the owner and the admin
  await panel.getByRole("button", { name: "Grant access" }).click();
  const dialog = page.getByRole("dialog");
  await dialog.getByLabel("Person").selectOption({ label: `E2E User (${member}) · member` });
  await dialog.getByLabel("For").selectOption("1d");
  await dialog.getByRole("button", { name: "Grant access" }).click();
  await expect(page.getByText("Access granted")).toBeVisible();
  const row = panel.getByRole("listitem").filter({ hasText: member });
  await expect(row).toContainText("Access until");

  // Then extends it to 30 days (Slice 3.3).
  await row.getByRole("button", { name: /^Extend/ }).click();
  const extend = page.getByRole("dialog");
  await extend.getByLabel("Access for").selectOption("30d");
  await extend.getByRole("button", { name: "Save" }).click();
  await expect(page.getByText("Access changed")).toBeVisible();

  // The member opens it now, and sees until when.
  await memberPage.goto("/vaults");
  await expect(memberPage.getByText(/Access until/)).toBeVisible();
  await memberPage
    .getByRole("link", { name: /Production/ })
    .first()
    .click();
  await expect(memberPage.getByRole("link", { name: /Prod DB/ }).first()).toBeVisible();

  // The admin revokes it.
  await row.getByRole("button", { name: /^Revoke/ }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Revoke access" }).click();
  await expect(page.getByText("Access revoked")).toBeVisible();
  await expect(panel.getByRole("listitem").filter({ hasText: member })).toHaveCount(0);

  // The member's open page finds out on its next request.
  await memberPage
    .getByRole("link", { name: /Prod DB/ })
    .first()
    .click();
  await expect(memberPage.getByText("Your access to this vault ended")).toBeVisible();
  await context.close();
});
