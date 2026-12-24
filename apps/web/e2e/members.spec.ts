import { expect, test } from "@playwright/test";
import { joinWorkspace, registerUser, seedWorkspace, signInForFeatureTest } from "./support";

/**
 * Slice 2.3 against the live API: a workspace's creator is its owner
 * member, and Settings → Members lists the workspace's members with roles.
 * (More members arrive through invitations, Slice 2.5.)
 */
test("the members page lists the workspace's members with their roles", async ({
  page,
  request,
}) => {
  const email = await registerUser(request);
  await seedWorkspace(request, email, "Acme Members");
  await signInForFeatureTest(page, email);

  await page.goto("/settings/members");
  const section = page.getByRole("region", { name: "Members of Acme Members" });
  await expect(section).toBeVisible();
  await expect(section).toContainText("1 member");

  const rows = section.getByRole("row");
  await expect(rows).toHaveCount(2); // header + the owner
  const owner = rows.nth(1);
  await expect(owner).toContainText(email);
  await expect(owner).toContainText("Owner");
  await expect(owner.getByText("You", { exact: true })).toBeVisible();
});

test("owners see who has no two-factor, and when each was last active", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Active Co");
  const plain = await joinWorkspace(request, owner, ws, "member", { twoFactor: false });
  await signInForFeatureTest(page, owner);

  await page.goto("/settings/members");
  const section = page.getByRole("region", { name: "Members of Active Co" });
  await expect(section.getByRole("columnheader", { name: "Last active" })).toBeVisible();
  await expect(section.getByRole("row").filter({ hasText: owner })).toContainText("today");
  const without = section.getByRole("checkbox", { name: /^Without two-factor/ });
  await without.check();
  await expect(section.getByRole("row").filter({ hasText: owner })).toHaveCount(0);
  await expect(section.getByRole("row").filter({ hasText: plain })).toHaveCount(1);
});
