import { randomUUID } from "node:crypto";
import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  PASSWORD,
  apiToken,
  grantVaultAccess,
  linkTo,
  readEmail,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
  skewClientClockBehind,
  verifyByEmail,
} from "./support";

/**
 * Slice 2.5 against the live stack: the owner invites an address as a
 * viewer from Settings → Members; the worker emails the invitation to
 * Mailpit; the invitee follows the link, creates an account, verifies their
 * email, accepts, and lands in the workspace, where a viewer sees no way to
 * open a secret's values.
 */
test("invite a viewer by email; they sign up, verify, accept, and can't reveal", async ({
  page,
  browser,
  request,
}) => {
  // The owner: verified (inviting needs it), with a workspace holding a secret.
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Invite Co");
  const vault = await seedVault(request, owner, ws, "Production");
  const secret = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
    data: { type: "password", label: "Prod DB", fields: { password: "hunter2-hunter2" } },
    headers: { Authorization: `Bearer ${await apiToken(request, owner)}`, "X-Workspace-ID": ws },
  });
  expect(secret.status(), await secret.text()).toBe(201);

  await signInForFeatureTest(page, owner);
  await page.goto("/settings/members");
  const invitee = `e2e-${randomUUID().slice(0, 12)}@example.com`;
  await page.getByRole("button", { name: "Invite", exact: true }).click();
  const form = page.getByRole("dialog", { name: "Invite people to Invite Co" });
  // Several at once: the one that's wrong is named, and nothing is sent yet.
  await form.getByLabel("Email addresses").fill(`${invitee}, not-an-address`);
  await form.getByLabel("Role").selectOption("viewer");
  await form.getByRole("button", { name: "Send invite" }).click();
  await expect(form.getByText("Not an email address: not-an-address")).toBeVisible();
  // The owner can't be invited: the other goes out, and theirs stays with why.
  await form.getByLabel("Email addresses").fill(`${invitee}\n${owner}`);
  await form.getByRole("button", { name: "Send invite" }).click();
  await expect(page.getByText(`${invitee} can join Invite Co`)).toBeVisible();
  await expect(form.getByLabel("Email addresses")).toHaveValue(owner);
  await form.getByRole("button", { name: "Cancel" }).click();
  await expect(page.getByRole("list", { name: "Open invites" })).toContainText(invitee);

  // The invitation, as the worker delivered it.
  const email = await readEmail(request, invitee, "invited to a Vaultly workspace");
  expect(email).toContain("Invite Co");
  const link = linkTo(email, "/invite#token=");

  // The invitee, in their own browser.
  const context = await browser.newContext();
  const guest = await context.newPage();
  await skewClientClockBehind(guest);
  await guest.goto(link);
  await expect(guest.getByRole("heading", { name: "You're invited to Vaultly" })).toBeVisible();
  expect(new URL(guest.url()).hash).toBe("");

  // Create an account with the invited address, then sign in back to the invite.
  await guest.getByRole("link", { name: "Create account" }).click();
  await guest.locator("#fullName").fill("Invited Viewer");
  await guest.locator("#email").fill(invitee);
  await guest.locator("#password").fill(PASSWORD);
  await guest.locator("#confirmPassword").fill(PASSWORD);
  await guest.getByRole("button", { name: "Create account" }).click();
  await guest.getByRole("link", { name: "Continue to sign in" }).click();
  await guest.waitForURL("**/signin?next=%2Finvite");
  await guest.locator("#email").fill(invitee);
  await guest.locator("#password").fill(PASSWORD);
  await guest.getByRole("button", { name: "Sign in", exact: true }).click();
  await guest.waitForURL("**/invite");

  // Accepting needs a verified address.
  await expect(guest.getByRole("heading", { name: "Join Invite Co" })).toBeVisible();
  await expect(guest.getByText("Verify your email address first")).toBeVisible();
  await verifyByEmail(request, invitee);
  await guest.getByRole("button", { name: "I've verified" }).click();
  await guest.getByRole("button", { name: "Accept invitation" }).click();
  await guest.waitForURL("**/vaults");

  // A new viewer starts with no vaults (Slice 3.1): Production is listed,
  // locked. Once granted, they open it.
  await expect(guest.getByRole("listitem").filter({ hasText: "Production" })).toContainText(
    "Request access",
  );
  await grantVaultAccess(request, owner, ws, vault, invitee);
  await guest.reload();

  // In the workspace as a viewer: the secret is listed, its values aren't offered.
  await guest
    .getByRole("link", { name: /Production/ })
    .first()
    .click();
  await guest
    .getByRole("link", { name: /Prod DB/ })
    .first()
    .click();
  await expect(guest.getByRole("heading", { name: "Prod DB" })).toBeVisible();
  await expect(guest.getByRole("button", { name: "Reveal" })).toHaveCount(0);
  await expect(guest.getByText("Viewers can't open values")).toBeVisible();
  await context.close();

  // The owner sees them as a viewer member, and the invite is no longer open.
  await page.reload();
  const members = page.getByRole("region", { name: "Members of Invite Co" });
  await expect(members).toContainText(invitee);
  await expect(members.getByRole("row").filter({ hasText: invitee })).toContainText("Viewer");
  await expect(page.getByRole("list", { name: "Open invites" })).toHaveCount(0);
});
