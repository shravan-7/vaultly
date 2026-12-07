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
  verifyByEmail,
} from "./support";

/**
 * Slice 2.6 against the live stack: owners and admins change roles and
 * remove people from Settings → Members, and the people affected see it on
 * their next request.
 */

async function seedTeam(request: APIRequestContext, name: string) {
  const owner = await registerUser(request);
  await verifyByEmail(request, owner);
  const ws = await seedWorkspace(request, owner, name);
  const vault = await seedVault(request, owner, ws, "Production");
  const secret = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
    data: { type: "password", label: "Prod DB", fields: { password: "hunter2-hunter2" } },
    headers: { Authorization: `Bearer ${await apiToken(request, owner)}`, "X-Workspace-ID": ws },
  });
  expect(secret.status(), await secret.text()).toBe(201);
  const admin = await joinWorkspace(request, owner, ws, "admin");
  const member = await joinWorkspace(request, owner, ws, "member");
  // Members open only the vaults they're granted (Slice 3.1).
  await grantVaultAccess(request, owner, ws, vault, member);
  return { owner, admin, member, ws };
}

/** Open the seeded secret in `page`, via the vault list. */
async function openSecret(page: Page) {
  await page.goto("/vaults");
  await page
    .getByRole("link", { name: /Production/ })
    .first()
    .click();
  await page
    .getByRole("link", { name: /Prod DB/ })
    .first()
    .click();
  await expect(page.getByRole("heading", { name: "Prod DB" })).toBeVisible();
}

test("an admin demotes a member to viewer and their reveal control disappears", async ({
  page,
  browser,
  request,
}) => {
  const team = await seedTeam(request, "Demote Co");

  // The member can reveal values.
  const context = await browser.newContext();
  const memberPage = await context.newPage();
  await signInForFeatureTest(memberPage, team.member);
  await openSecret(memberPage);
  await expect(memberPage.getByRole("button", { name: "Reveal" })).toBeVisible();

  // The admin demotes them. The admin can't touch the owner or themselves.
  await signInForFeatureTest(page, team.admin);
  await page.goto("/settings/members");
  const members = page.getByRole("region", { name: "Members of Demote Co" });
  await expect(members.getByRole("combobox")).toHaveCount(1); // only the member
  await expect(members.getByRole("button", { name: /^Remove/ })).toHaveCount(1);
  await members.getByRole("combobox", { name: `Role for E2E User` }).selectOption("viewer");
  await expect(page.getByText("E2E User is now viewer")).toBeVisible();

  // The member, on their next look, can no longer reveal.
  await openSecret(memberPage);
  await expect(memberPage.getByRole("button", { name: "Reveal" })).toHaveCount(0);
  await expect(memberPage.getByText("Viewers can't open values")).toBeVisible();
  await context.close();
});

test("the owner removes a member, who is moved out on their next request", async ({
  page,
  browser,
  request,
}) => {
  const team = await seedTeam(request, "Remove Co");

  const context = await browser.newContext();
  const memberPage = await context.newPage();
  await signInForFeatureTest(memberPage, team.member);
  await memberPage.goto("/vaults");
  await expect(memberPage.getByRole("link", { name: /Production/ }).first()).toBeVisible();

  await signInForFeatureTest(page, team.owner);
  await page.goto("/settings/members");
  const members = page.getByRole("region", { name: "Members of Remove Co" });
  const row = members.getByRole("row").filter({ hasText: team.member });
  await row.getByRole("button", { name: /^Remove/ }).click();
  const dialog = page.getByRole("dialog");
  await expect(dialog).toContainText("Remove E2E User from Remove Co?");
  await expect(dialog).toContainText("Their share links will be revoked.");
  await dialog.getByRole("button", { name: "Remove" }).click();
  await expect(members.getByRole("row").filter({ hasText: team.member })).toHaveCount(0);

  // The member's open app: the next workspace request is refused, and the
  // app drops the workspace and says so.
  await memberPage
    .getByRole("link", { name: /Production/ })
    .first()
    .click();
  await expect(memberPage.getByText("You no longer have access to Remove Co")).toBeVisible();
  await context.close();
});

test("a member leaves from Settings → Workspace; the owner can't", async ({
  page,
  browser,
  request,
}) => {
  const team = await seedTeam(request, "Leave Co");

  const context = await browser.newContext();
  const ownerPage = await context.newPage();
  await signInForFeatureTest(ownerPage, team.owner);
  await ownerPage.goto("/settings/workspace");
  await expect(ownerPage.getByRole("heading", { name: "Delete workspace" })).toBeVisible();
  await expect(ownerPage.getByRole("button", { name: "Leave workspace" })).toHaveCount(0);
  await context.close();

  await signInForFeatureTest(page, team.member);
  await page.goto("/settings/workspace");
  await page.getByRole("button", { name: "Leave workspace" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Leave workspace" }).click();
  await page.waitForURL("**/workspaces");
  await expect(page.getByText("You left the workspace")).toBeVisible();
  await expect(page.locator("main").getByText("Leave Co")).toHaveCount(0);
});
