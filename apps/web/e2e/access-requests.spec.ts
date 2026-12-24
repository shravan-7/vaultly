import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  joinWorkspace,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/**
 * Slice 3.2 against the live stack: a member asks for a locked vault, an
 * admin approves it for a day from Access requests, and the member opens
 * the vault and sees until when.
 */
test("a member requests a vault, an admin approves it for a day, and the member opens it", async ({
  page,
  browser,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Request Co");
  const vault = await seedVault(request, owner, ws, "Production");
  const secret = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
    data: { type: "password", label: "Prod DB", fields: { password: "hunter2-hunter2" } },
    headers: { Authorization: `Bearer ${await apiToken(request, owner)}`, "X-Workspace-ID": ws },
  });
  expect(secret.status(), await secret.text()).toBe(201);
  const admin = await joinWorkspace(request, owner, ws, "admin");
  const member = await joinWorkspace(request, owner, ws, "member");

  // The member opens the locked vault and asks for it.
  const context = await browser.newContext();
  const memberPage = await context.newPage();
  await signInForFeatureTest(memberPage, member);
  await memberPage.goto("/vaults");
  await memberPage.getByRole("link", { name: "Production" }).click();
  await expect(memberPage.getByText("You don't have access to Production")).toBeVisible();
  await memberPage.getByRole("button", { name: "Request access" }).click();
  const ask = memberPage.getByRole("dialog");
  await ask.getByLabel("Message (optional)").fill("Debugging the payment outage");
  await ask.getByRole("button", { name: "Send request" }).click();
  await expect(memberPage.getByText("Access requested")).toBeVisible();
  await expect(memberPage.getByText("Requested. An owner or admin will decide.")).toBeVisible();

  // The admin sees it in the queue, with the message, and approves for a day.
  await signInForFeatureTest(page, admin);
  await page.goto("/access-requests");
  await expect(page.getByRole("link", { name: /Access requests 1 pending/ }).first()).toBeVisible();
  const queue = page.getByRole("list", { name: "Pending requests" });
  await expect(queue).toContainText("Production");
  await expect(queue).toContainText("Debugging the payment outage");
  await queue.getByRole("button", { name: /^Approve/ }).click();
  const decide = page.getByRole("dialog");
  await decide.getByLabel("For").selectOption("1d");
  await decide.getByRole("button", { name: "Approve" }).click();
  await expect(page.getByText("Request approved")).toBeVisible();
  await expect(page.getByText("No pending requests")).toBeVisible();
  const decisions = page.getByRole("list", { name: "Decisions" });
  await expect(decisions).toContainText("asked for Production");
  await expect(decisions).toContainText("Approved by E2E User");

  // The member opens the vault now, and sees until when.
  await memberPage.goto("/vaults");
  await expect(memberPage.getByText(/Access until/)).toBeVisible();
  await memberPage
    .getByRole("link", { name: /Production/ })
    .first()
    .click();
  await expect(memberPage.getByRole("link", { name: /Prod DB/ }).first()).toBeVisible();
  await expect(memberPage.getByText(/until /).first()).toBeVisible();

  // And their request shows as approved.
  await memberPage.goto("/access-requests");
  const mine = memberPage.getByRole("list", { name: "My requests" });
  await expect(mine).toContainText("Approved");
  await expect(mine).toContainText("Access until");
  await context.close();
});
