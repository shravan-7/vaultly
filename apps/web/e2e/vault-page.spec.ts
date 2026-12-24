import { expect, test } from "@playwright/test";
import {
  grantVaultAccess,
  joinWorkspace,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/** The vault page: its tabs, and what a secret's row can do. */

test("a vault's secrets, access and activity, and copying from a row", async ({
  page,
  request,
  browser,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Vault page");
  const vault = await seedVault(request, owner, ws, "Production");
  const member = await joinWorkspace(request, owner, ws, "viewer");
  await grantVaultAccess(request, owner, ws, vault, member);
  await signInForFeatureTest(page, owner);
  await page.context().grantPermissions(["clipboard-read", "clipboard-write"]);

  await page.goto(`/vaults/${vault}/secrets/new`);
  await page.getByRole("button", { name: /^Password/ }).click();
  await page.getByLabel("Label", { exact: true }).fill("Registrar");
  await page.getByLabel("Password", { exact: true }).fill("hG7#pQ2vLm9z");
  await page.getByRole("button", { name: "Store secret" }).click();
  await expect(page.getByRole("heading", { name: "Registrar", level: 1 })).toBeVisible();

  // Its page says who can open it, and what was done with it.
  await expect(page.getByRole("region", { name: "Who can open it" })).toContainText("viewer");
  await expect(page.getByRole("region", { name: "Recent activity" })).toContainText("stored");

  // Copy and share without opening the secret.
  await page.goto(`/vaults/${vault}`);
  await page.getByRole("button", { name: "Copy password of Registrar" }).click();
  await expect.poll(() => page.evaluate(() => navigator.clipboard.readText())).toBe("hG7#pQ2vLm9z");
  await page.getByRole("button", { name: "Share Registrar" }).click();
  await expect(page.getByRole("dialog")).toContainText("Registrar");
  await page.keyboard.press("Escape");

  // The tabs keep to the address, so Back works.
  const tabs = page.getByRole("navigation", { name: "Vault", exact: true });
  await tabs.getByRole("link", { name: "Access" }).click();
  await expect(page.getByRole("region", { name: "Access" })).toContainText(member);
  await tabs.getByRole("link", { name: "Activity" }).click();
  const activity = page.getByRole("region", { name: "Activity" });
  await expect(activity).toContainText("Registrar");
  await page.goBack();
  await expect(page.getByRole("region", { name: "Access" })).toBeVisible();

  // A viewer has the secrets only, even with a link to another tab.
  const context = await browser.newContext();
  const viewer = await context.newPage();
  await signInForFeatureTest(viewer, member);
  await viewer.goto(`/vaults/${vault}?tab=access`);
  await expect(viewer.getByRole("link", { name: "Registrar" })).toBeVisible();
  await expect(viewer.getByRole("navigation", { name: "Vault", exact: true })).toHaveCount(0);
  await expect(viewer.getByRole("button", { name: /^Copy/ })).toHaveCount(0);
  await expect(viewer.getByRole("button", { name: "More" })).toHaveCount(0);
  await context.close();
});
