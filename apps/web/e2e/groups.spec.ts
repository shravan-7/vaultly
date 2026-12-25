import { expect, test } from "@playwright/test";
import {
  joinWorkspace,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/**
 * Groups (ADR-090): an owner puts a member and a vault in a group, the member
 * can open the vault, and loses it when they are taken out.
 */
test("a group opens its vaults to the people in it", async ({ page, browser, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Groups Co");
  const vault = await seedVault(request, owner, ws, "Production");
  const staging = await seedVault(request, owner, ws, "Staging");
  const member = await joinWorkspace(request, owner, ws, "member");

  await signInForFeatureTest(page, owner);
  await page.goto("/settings/profile");
  await page.getByRole("link", { name: "Groups" }).click();
  await expect(page.getByText("No groups", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "New group" }).click();
  const create = page.getByRole("dialog", { name: "New group" });
  await create.getByLabel("Name").fill("Backend");
  await create.getByRole("button", { name: "Create" }).click();
  await page.waitForURL("**/settings/groups/*");
  await expect(page.getByRole("heading", { name: "Backend", exact: true })).toBeVisible();

  await page.getByLabel("Add someone").first().selectOption({ index: 1 });
  await page.getByRole("button", { name: "Add someone" }).click();
  await expect(page.getByRole("list", { name: "People" })).toContainText(member);
  await page.getByLabel("Add a vault").first().selectOption({ label: "Production" });
  await page.getByRole("button", { name: "Add a vault" }).click();
  await expect(page.getByRole("list", { name: "Vaults", exact: true })).toContainText("Production");

  // The member can open it, and sees where that comes from.
  const context = await browser.newContext();
  const memberPage = await context.newPage();
  await signInForFeatureTest(memberPage, member);
  await memberPage.goto("/access");
  const mine = memberPage.getByRole("list", { name: "Vaults you can open" });
  await expect(mine).toContainText("Production");
  await expect(mine).toContainText("Through Backend");
  await expect(mine).toContainText("Permanent");

  // The overview sends the owner to the group rather than offering to revoke.
  const group = page.url();
  await page.goto("/access");
  const grants = page.getByRole("list", { name: "People" });
  await expect(grants).toContainText("1 vault");
  await expect(grants.getByRole("link", { name: "Backend" })).toBeVisible();
  await expect(grants.getByRole("button", { name: /^Revoke/ })).toHaveCount(0);

  // The vault itself can be shared with the group.
  await page.goto(`/vaults/${staging}`);
  await page.getByRole("button", { name: "Share vault" }).click();
  const share = page.getByRole("dialog", { name: "Grant access to Staging" });
  await share.getByRole("checkbox", { name: /Backend/ }).check();
  await expect(share.getByText(/A group keeps the vault/)).toBeVisible();
  await share.getByRole("button", { name: "Grant access" }).click();
  await expect(page.getByText("Backend can open Staging.")).toBeVisible();
  await memberPage.goto(`/vaults/${staging}`);
  await expect(memberPage.getByRole("heading", { name: "Staging" })).toBeVisible();

  await page.goto(group);
  await page
    .getByRole("list", { name: "People" })
    .getByRole("button", { name: /^Remove/ })
    .click();
  await page
    .getByRole("dialog", { name: /^Remove .* from Backend/ })
    .getByRole("button", { name: "Remove", exact: true })
    .click();
  await expect(page.getByText("Nobody is in it yet.")).toBeVisible();
  await memberPage.goto(`/vaults/${vault}`);
  await expect(memberPage.getByRole("button", { name: "Request access" })).toBeVisible();
  await context.close();
});
