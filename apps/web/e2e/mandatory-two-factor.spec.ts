import { expect, test } from "@playwright/test";
import {
  PASSWORD,
  joinWorkspace,
  registerUser,
  seedWorkspace,
  signInForFeatureTest,
  totpCode,
} from "./support";

/**
 * Slice 4.5 against the live stack: an admin without two-factor is stopped
 * at the workspace, sets up an authenticator app from the gate, and gets in.
 * The owner then sees who has it on the members page.
 */
test("an admin without two-factor hits the gate, sets up TOTP, and gets in", async ({
  page,
  browser,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Gate Co");
  const admin = await joinWorkspace(request, owner, ws, "admin", { twoFactor: false });

  await signInForFeatureTest(page, admin);
  const gate = page.getByRole("region", { name: "Turn on two-factor authentication" });
  await expect(gate).toContainText(
    "As an admin of Gate Co, you must turn on two-factor authentication to continue.",
  );
  await expect(gate.getByRole("link", { name: "Switch workspace" })).toBeVisible();

  // Their account settings stay open.
  await gate.getByRole("link", { name: "Set up now" }).click();
  await page.waitForURL("**/settings/security");
  await page.getByRole("button", { name: "Set up authenticator app" }).click();
  const setup = page.getByRole("dialog");
  await setup.getByLabel("Password").fill(PASSWORD);
  await setup.getByRole("button", { name: "Continue" }).click();
  const secret = (await setup.getByLabel("Setup key").textContent())?.trim() ?? "";
  await setup.getByLabel("Code from the app").fill(totpCode(secret));
  await setup.getByRole("button", { name: "Turn on" }).click();
  await setup.getByRole("button", { name: "I've saved them" }).click();
  await expect(page.getByText("Two-factor authentication is on")).toBeVisible();

  // Now the workspace opens.
  await page.goto("/vaults");
  await expect(page.getByRole("heading", { name: "Vaults", level: 1 })).toBeVisible();
  await expect(gate).toHaveCount(0);

  // The owner sees who has two-factor on.
  const context = await browser.newContext();
  const ownerPage = await context.newPage();
  await signInForFeatureTest(ownerPage, owner);
  await ownerPage.goto("/settings/members");
  const members = ownerPage.getByRole("region", { name: "Members of Gate Co" });
  await expect(members.getByLabel("Two-factor authentication on")).toHaveCount(2);
  await context.close();
});
