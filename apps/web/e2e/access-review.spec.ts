import { expect, test } from "@playwright/test";
import {
  grantVaultAccess,
  joinWorkspace,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
  verifyByEmail,
} from "./support";

/**
 * Slice 3.4 against the live stack: an admin opens a member's access from
 * the Members page, narrows the overview to one vault, and revokes the
 * grant inline. The member's own My access no longer lists it.
 */
test("an admin finds a member's grant in the overview by filtering, and revokes it", async ({
  page,
  browser,
  request,
}) => {
  const owner = await registerUser(request);
  await verifyByEmail(request, owner);
  const ws = await seedWorkspace(request, owner, "Review Co");
  const production = await seedVault(request, owner, ws, "Production");
  const staging = await seedVault(request, owner, ws, "Staging");
  const admin = await joinWorkspace(request, owner, ws, "admin");
  const member = await joinWorkspace(request, owner, ws, "member");
  const other = await joinWorkspace(request, owner, ws, "viewer");
  await grantVaultAccess(request, owner, ws, production, member);
  await grantVaultAccess(request, owner, ws, staging, member);
  await grantVaultAccess(request, owner, ws, production, other);

  // The overview lists every grant, and who opens every vault by role.
  await signInForFeatureTest(page, admin);
  await page.goto("/access");
  const grants = page.getByRole("list", { name: "Grants" });
  await expect(grants.getByRole("listitem")).toHaveCount(3);
  await expect(page.getByText(/\(owner\), .*\(admin\)/)).toBeVisible();

  // The Members page links to one member's access, already filtered.
  await page.goto("/settings/members");
  await page
    .getByRole("row")
    .filter({ hasText: member })
    .getByRole("link", { name: /vault access$/ })
    .click();
  await page.waitForURL("**/access?userId=*");
  await expect(grants.getByRole("listitem")).toHaveCount(2);

  // Narrow to Production.
  await page.getByLabel("Vault").selectOption({ label: "Production" });
  await expect(grants.getByRole("listitem")).toHaveCount(1);
  await expect(grants).toContainText(member);

  // Revoke it inline.
  await grants.getByRole("button", { name: /^Revoke/ }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Revoke access" }).click();
  await expect(page.getByText("Access revoked")).toBeVisible();
  await expect(page.getByText("No grants match")).toBeVisible();

  // The member's own view shows only Staging now.
  const context = await browser.newContext();
  const memberPage = await context.newPage();
  await signInForFeatureTest(memberPage, member);
  await memberPage.goto("/access");
  const mine = memberPage.getByRole("list", { name: "Vaults you can open" });
  await expect(mine).toContainText("Staging");
  await expect(mine).not.toContainText("Production");
  await expect(memberPage.getByRole("tab", { name: "Overview" })).toHaveCount(0);
  await context.close();
});
