import { expect, test } from "@playwright/test";
import {
  joinWorkspace,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/** The sidebar, the bar over each page, and the menu on a phone (ADR-101). */

test("the sidebar opens a vault, and the bar leads back up", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Shell");
  await seedVault(request, owner, ws, "Production");
  await seedVault(request, owner, ws, "Staging");
  await signInForFeatureTest(page, owner);
  await page.goto("/dashboard");

  const vaults = page.getByRole("list", { name: "Your vaults" });
  await expect(vaults.getByRole("link")).toHaveText([/^Production/, /^Staging/]);
  await vaults.getByRole("link", { name: /^Staging/ }).click();
  await expect(page.getByRole("heading", { name: "Staging", level: 1 })).toBeVisible();
  await expect(vaults.getByRole("link", { name: /^Staging/ })).toHaveAttribute(
    "aria-current",
    "page",
  );

  const trail = page.getByRole("navigation", { name: "Breadcrumb" });
  await expect(trail.getByRole("listitem")).toHaveText(["Vaults", "Staging"]);
  await trail.getByRole("link", { name: "Vaults" }).click();
  await expect(page.getByRole("heading", { name: "Vaults", level: 1 })).toBeVisible();

  // The + works on the list's own page too, and the new vault joins the sidebar.
  await page.getByRole("link", { name: "New vault" }).click();
  await page.getByRole("dialog").getByLabel("Name").fill("Payments");
  await page.getByRole("dialog").getByRole("button", { name: "Create vault" }).click();
  await expect(vaults.getByRole("link", { name: /^Payments/ })).toBeVisible();
});

test("the pages of an area are tabs, by role", async ({ page, browser, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Areas");
  const viewer = await joinWorkspace(request, owner, ws, "viewer");
  await signInForFeatureTest(page, owner);
  await page.goto("/dashboard");

  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: /^Review/ })
    .click();
  const tabs = page.getByRole("navigation", { name: "Review" });
  await expect(tabs.getByRole("link")).toHaveText(["Expiring", "Health", "Audit log", "Trash"]);
  await tabs.getByRole("link", { name: "Trash" }).click();
  await expect(page.getByRole("heading", { name: "Trash", level: 1 })).toBeVisible();

  const theirs = await browser.newPage();
  await signInForFeatureTest(theirs, viewer);
  await theirs.goto("/vaults/expiring");
  const theirTabs = theirs.getByRole("navigation", { name: "Review" });
  await expect(theirTabs.getByRole("link", { name: "Expiring" })).toBeVisible();
  await expect(theirTabs.getByRole("link", { name: "Trash" })).toHaveCount(0);
  await theirs.close();
});

test("on a phone the menu has all of the sidebar", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Pocket");
  await seedVault(request, owner, ws, "Production");
  await page.setViewportSize({ width: 390, height: 844 });
  await signInForFeatureTest(page, owner);
  await page.goto("/dashboard");

  const open = page.getByRole("button", { name: "Open menu" });
  await open.click();
  const menu = page.getByRole("dialog", { name: "Main menu" });
  await expect(menu.getByRole("button", { name: "Pocket" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(menu).toBeHidden();
  await expect(open).toBeFocused();

  await open.click();
  await menu.getByRole("link", { name: /^Production/ }).click();
  await expect(menu).toBeHidden();
  await expect(page.getByRole("heading", { name: "Production", level: 1 })).toBeVisible();
});

test("the keyboard's shortcuts are listed, on ? and in the menu", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Keys");
  await seedVault(request, owner, ws, "Production");
  await signInForFeatureTest(page, owner);
  await page.goto("/vaults");
  const search = page.getByRole("searchbox", { name: "Search vaults" });
  await expect(search).toBeVisible();

  const list = page.getByRole("dialog", { name: "Keyboard shortcuts" });
  await page.keyboard.press("?");
  await expect(list).toContainText("Search the list");
  await page.keyboard.press("/");
  await expect(
    page.getByRole("searchbox", { name: "Search vaults", includeHidden: true }),
    "nothing behind the list takes a key",
  ).not.toBeFocused();
  await page.keyboard.press("Escape");
  await expect(list).toHaveCount(0);

  await page.keyboard.press("/");
  await expect(search).toBeFocused();
  await page.keyboard.press("?");
  await expect(search).toHaveValue("?");
  await expect(list).toHaveCount(0);

  await page.getByRole("button", { name: /E2E User/ }).click();
  await page.getByRole("menuitem", { name: "Keyboard shortcuts" }).click();
  await expect(list).toBeVisible();
});
