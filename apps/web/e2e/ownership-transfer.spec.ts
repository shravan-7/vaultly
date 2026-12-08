import { expect, test } from "@playwright/test";
import {
  confirmItsYou,
  PASSWORD,
  joinWorkspace,
  registerUser,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/**
 * Slice 2.7 against the live stack: the owner hands the workspace to an
 * admin from Settings → Workspace, confirming with the workspace's name and
 * their password. They become an admin at once, and can then leave.
 */
test("the owner transfers ownership to an admin, then leaves", async ({
  page,
  browser,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Transfer Co");
  const admin = await joinWorkspace(request, owner, ws, "admin");

  await signInForFeatureTest(page, owner);
  await page.goto("/settings/workspace");
  const section = page.getByRole("region", { name: "Transfer ownership" });
  await expect(section.getByLabel("New owner")).toContainText(admin);
  await section.getByRole("button", { name: "Transfer ownership" }).click();

  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("Transfer ownership of Transfer Co to E2E User?");
  await expect(dialog).toContainText("You'll become an admin");
  const confirm = dialog.getByRole("button", { name: "Transfer ownership" });
  await dialog.getByLabel("Type Transfer Co to confirm").fill("Transfer Co");
  await expect(confirm).toBeDisabled(); // the password too

  // A wrong password is refused, and nothing changes.
  await dialog.getByLabel("Your password").fill("not-my-password");
  await confirm.click();
  // Handing it over needs re-verification (Slice 4.4); with two-factor on,
  // that's a code, asked once.
  await confirmItsYou(page, owner);
  await expect(dialog.getByRole("alert")).toContainText("That password isn't right.");

  await dialog.getByLabel("Your password").fill(PASSWORD);
  await confirm.click();
  await expect(page.getByText("E2E User now owns Transfer Co")).toBeVisible();

  // Now an admin: no transfer or delete, and a way out.
  await expect(page.getByRole("region", { name: "Transfer ownership" })).toHaveCount(0);
  await expect(page.getByRole("heading", { name: "Delete workspace" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Leave workspace" })).toBeVisible();

  // The new owner sees themselves as the owner.
  const context = await browser.newContext();
  const adminPage = await context.newPage();
  await signInForFeatureTest(adminPage, admin);
  await adminPage.goto("/settings/members");
  const members = adminPage.getByRole("region", { name: "Members of Transfer Co" });
  await expect(members.getByRole("row").filter({ hasText: admin })).toContainText("Owner");
  await context.close();

  // The former owner can leave.
  await page.getByRole("button", { name: "Leave workspace" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Leave workspace" }).click();
  await page.waitForURL("**/workspaces");
  await expect(page.locator("main").getByText("Transfer Co")).toHaveCount(0);
});
