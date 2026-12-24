import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  joinWorkspace,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
  userId,
} from "./support";

/**
 * Slice 10.1 against the live stack: someone with an account is invited,
 * finds it under the bell and accepts it from there; a role change shows up
 * the same way and is marked read in place.
 */
test("accept an invitation from the bell, then read about a role change", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Bell Co");
  const invitee = await registerUser(request);
  const headers = { Authorization: `Bearer ${await apiToken(request, owner)}` };
  const invited = await request.post(`${API_BASE}/workspaces/${ws}/invites`, {
    data: { email: invitee, role: "viewer" },
    headers,
  });
  expect(invited.status(), await invited.text()).toBe(201);

  await signInForFeatureTest(page, invitee);
  await page.getByRole("button", { name: "Notifications, 1 unread" }).click();
  await page
    .getByRole("button", { name: /invited you to Bell Co/ })
    .first()
    .click();
  await page.waitForURL("**/invite");
  await expect(page.getByRole("heading", { name: "Join Bell Co" })).toBeVisible();
  await page.getByRole("button", { name: "Accept invitation" }).click();
  await page.waitForURL((url) => !url.pathname.startsWith("/invite"));
  await expect(page.getByRole("button", { name: "Notifications", exact: true })).toBeVisible();

  const id = await userId(request, invitee);
  const changed = await request.patch(`${API_BASE}/workspaces/${ws}/members/${id}/role`, {
    data: { role: "member" },
    // A new token: the first may have run out by now.
    headers: { Authorization: `Bearer ${await apiToken(request, owner)}` },
  });
  expect(changed.status(), await changed.text()).toBe(200);
  await page.reload();
  await page.getByRole("button", { name: "Notifications, 1 unread" }).click();
  await expect(page.getByText("Your role in Bell Co is now member")).toBeVisible();
  await page.getByRole("button", { name: "Mark read: Your role in Bell Co is now member" }).click();
  await expect(page.getByRole("button", { name: /^Mark read/ })).toHaveCount(0);
  // Read, but still there.
  await expect(page.getByText("Your role in Bell Co is now member")).toBeVisible();
});

/** A request in a workspace that isn't the current one: following it switches. */
test("following a notification switches to its workspace; all are marked read at once", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  await seedWorkspace(request, owner, "First Co");
  const second = await seedWorkspace(request, owner, "Second Co");
  const vaults = [
    await seedVault(request, owner, second, "Production"),
    await seedVault(request, owner, second, "Staging"),
  ];
  const member = await joinWorkspace(request, owner, second, "member");
  for (const vaultId of vaults) {
    const asked = await request.post(`${API_BASE}/access-requests`, {
      data: { vaultId, message: "" },
      headers: {
        Authorization: `Bearer ${await apiToken(request, member)}`,
        "X-Workspace-ID": second,
      },
    });
    expect(asked.status(), await asked.text()).toBe(201);
  }

  await signInForFeatureTest(page, owner);
  await page.getByRole("button", { name: "Notifications, 2 unread" }).click();
  await page
    .getByRole("button", { name: /asked for access to Production/ })
    .first()
    .click();
  await page.waitForURL("**/access-requests");
  await expect(page.getByRole("list", { name: "Pending requests" })).toContainText("Production");

  await page.getByRole("button", { name: "Notifications, 1 unread" }).click();
  await page.getByRole("button", { name: "Mark all read" }).click();
  await expect(page.getByRole("button", { name: "Mark all read" })).toHaveCount(0);
});

test("choose which notifications also come by email", async ({ page, request }) => {
  const user = await registerUser(request);
  await signInForFeatureTest(page, user);
  await page.goto("/settings/notifications");
  const roles = page.getByRole("checkbox", { name: "Changes to your role" });
  await expect(roles).toBeChecked();
  await expect(page.getByRole("checkbox", { name: "Two-factor resets" })).toBeDisabled();
  const saved = page.waitForResponse(
    (r) => r.url().endsWith("/notification-preferences") && r.request().method() === "PUT",
  );
  await roles.click();
  expect((await saved).status()).toBe(200);
  await page.reload();
  await expect(page.getByRole("checkbox", { name: "Changes to your role" })).not.toBeChecked();
});
