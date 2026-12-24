import { expect, test } from "@playwright/test";
import { registerUser, seedWorkspace, signInForFeatureTest } from "./support";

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
