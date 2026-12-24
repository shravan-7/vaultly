import { expect, test } from "@playwright/test";
import { PASSWORD, confirmItsYou, execE2eSql, registerUser, signInForFeatureTest } from "./support";

/**
 * Slice 9.3 against the live stack: an instance admin finds an account in
 * the admin area and disables it, confirming it's them; that person can't
 * sign in any more, and the instance audit log says who did it.
 */
test("an instance admin disables an account, which can no longer sign in", async ({
  page,
  browser,
  request,
}) => {
  const admin = await registerUser(request);
  const person = await registerUser(request, { twoFactor: false });
  // The suite's database isn't empty, so its first account isn't this one.
  execE2eSql(`UPDATE users SET is_instance_admin = true WHERE email = '${admin}'`);

  await signInForFeatureTest(page, admin);
  await page
    .getByRole("navigation", { name: "Main" })
    .getByRole("link", { name: "Instance admin" })
    .click();
  await page.waitForURL("**/admin");

  await page.getByRole("searchbox", { name: "Search by email or name" }).fill(person);
  await page.getByRole("searchbox", { name: "Search by email or name" }).press("Enter");
  const accounts = page.getByRole("list", { name: "Accounts" });
  await expect(accounts.getByRole("listitem")).toHaveCount(1);
  // One row; the rest of it opens.
  await expect(accounts.getByText("Signs in with")).toBeHidden();
  await accounts.getByText(person).last().click();
  await expect(accounts.getByText("Signs in with")).toBeVisible();
  await accounts.getByRole("button", { name: `Manage ${person}` }).click();
  await page.getByRole("menuitem", { name: "Disable account" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Disable account" }).click();
  await confirmItsYou(page, admin);
  await expect(accounts).toContainText("Disabled");

  // Nothing secret is on the page: it's about accounts.
  await expect(page.getByText(PASSWORD)).toHaveCount(0);

  const theirs = await browser.newContext();
  const theirPage = await theirs.newPage();
  await theirPage.goto("/signin");
  await theirPage.locator("#email").fill(person);
  await theirPage.locator("#password").fill(PASSWORD);
  await theirPage.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(theirPage.getByText("This account is disabled.")).toBeVisible();
  await theirs.close();

  await page
    .getByRole("navigation", { name: "Admin sections" })
    .getByRole("link", { name: "Audit log" })
    .click();
  await expect(page.getByRole("list", { name: "Instance audit log" })).toContainText(
    `instance admin ${admin} disabled ${person}`,
  );
});
