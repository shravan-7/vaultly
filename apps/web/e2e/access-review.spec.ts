import { expect, test } from "@playwright/test";
import {
  grantVaultAccess,
  joinWorkspace,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/**
 * Slice 3.4 against the live stack: an admin opens a member's access from
 * the Members page, narrows it to one vault, and revokes the grant there. The member's own My access no longer lists it.
 */
test("an admin finds a member's grant in the overview by filtering, and revokes it", async ({
  page,
  browser,
  request,
}) => {
  const owner = await registerUser(request);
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
  const people = page.getByRole("list", { name: "People" });
  await expect(people.locator("summary")).toHaveCount(2);
  await expect(people.locator("summary").filter({ hasText: member })).toContainText("2 vaults");
  await expect(
    page.getByRole("list", { name: "Open every vault" }).getByRole("listitem"),
  ).toHaveCount(2);

  // By vault, the other way around; opened, it names who.
  await page.getByRole("tab", { name: "By vault" }).click();
  const vaults = page.getByRole("list", { name: "Vaults", exact: true });
  const inProduction = vaults.locator("summary").filter({ hasText: "Production" });
  await expect(inProduction).toContainText("2 people");
  await inProduction.click();
  await expect(
    page.getByRole("list", { name: "Grants: Production" }).getByRole("listitem"),
  ).toHaveCount(2);

  // Narrowing the list keeps it by vault.
  await page.getByLabel("Vault", { exact: true }).selectOption({ label: "Staging" });
  await expect(vaults.locator("summary")).toHaveCount(1);
  await expect(page.getByRole("tab", { name: "By vault" })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await page.getByLabel("Vault", { exact: true }).selectOption({ label: "All vaults" });

  // Two people get Staging at once; one has it already.
  await page.getByRole("button", { name: "Grant access" }).click();
  const grant = page.getByRole("dialog", { name: "Grant access" });
  await grant.getByRole("checkbox", { name: new RegExp(member) }).check();
  await grant.getByRole("checkbox", { name: new RegExp(other) }).check();
  await grant.getByRole("checkbox", { name: "Staging" }).check();
  await grant.getByRole("button", { name: "Grant access" }).click();
  await expect(page.getByText(/2 people can open Staging\. Access someone had/)).toBeVisible();
  await expect(vaults.locator("summary").filter({ hasText: "Staging" })).toContainText("2 people");

  // The Members page links to one member's access, already filtered.
  await page.goto("/settings/members");
  await page
    .getByRole("row")
    .filter({ hasText: member })
    .getByRole("link", { name: /vault access$/ })
    .click();
  await page.waitForURL("**/access?userId=*");
  const grants = page.getByRole("list", { name: /^Grants: / });
  await expect(grants.getByRole("listitem")).toHaveCount(2);

  // Narrow to Production.
  await page.getByLabel("Vault", { exact: true }).selectOption({ label: "Production" });
  await expect(grants.getByRole("listitem")).toHaveCount(1);
  await expect(people).toContainText(member);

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
  await expect(memberPage.getByRole("tab", { name: "By person" })).toHaveCount(0);
  await context.close();
});
