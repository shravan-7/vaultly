import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  grantVaultAccess,
  joinWorkspace,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
  userId,
} from "./support";

/** Joining and leaving (ADR-087): access that comes with an invite, and what to change after. */

test("an invite names the vaults it opens", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Joiners");
  await seedVault(request, owner, ws, "Production");
  await seedVault(request, owner, ws, "Staging");
  await signInForFeatureTest(page, owner);
  await page.goto("/settings/members");

  await page.getByRole("button", { name: "Invite", exact: true }).click();
  const form = page.getByRole("dialog", { name: /^Invite people/ });
  const vaults = form.getByRole("group", { name: "Vaults they can open when they join" });
  await vaults.getByLabel("Staging").check();
  await expect(vaults.getByLabel("Access lasts")).toHaveValue("7");
  await vaults.getByLabel("Access lasts").selectOption("30 days");
  // An admin opens every vault already.
  await form.getByLabel("Role", { exact: true }).selectOption("admin");
  await expect(vaults).toHaveCount(0);
  await form.getByLabel("Role", { exact: true }).selectOption("member");
  await expect(vaults.getByLabel("Staging")).toBeChecked();

  await form.getByLabel("Email addresses").fill("new-hire@example.com");
  await form.getByRole("button", { name: "Send invite" }).click();
  await expect(form).toBeHidden();
  const open = page.getByRole("list", { name: "Open invites" });
  await expect(open).toContainText("new-hire@example.com");
  await expect(open).toContainText("Opens Staging for 30 days");
});

test("removing someone leads to the secrets they know, until each has a new value", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Leavers");
  const vault = await seedVault(request, owner, ws, "Production");
  // Fetched each time: access tokens last seconds here.
  const ownerHeaders = async () => ({
    Authorization: `Bearer ${await apiToken(request, owner)}`,
    "X-Workspace-ID": ws,
  });
  const make = async (label: string) => {
    const res = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
      headers: await ownerHeaders(),
      data: { type: "password", label, fields: { password: "hunter2-hunter2" } },
    });
    expect(res.status(), await res.text()).toBe(201);
    return ((await res.json()) as { data: { id: string } }).data.id;
  };
  const opened = await make("Prod DB");
  await make("Never opened");
  const retired = await make("Retired");

  const leaver = await joinWorkspace(request, owner, ws, "member");
  await grantVaultAccess(request, owner, ws, vault, leaver);
  for (const secret of [retired, opened]) {
    const reveal = await request.get(`${API_BASE}/vaults/${vault}/secrets/${secret}?reveal=true`, {
      headers: {
        Authorization: `Bearer ${await apiToken(request, leaver)}`,
        "X-Workspace-ID": ws,
      },
    });
    expect(reveal.status()).toBe(200);
  }
  const id = await userId(request, leaver);

  await signInForFeatureTest(page, owner);
  await page.goto("/settings/members");
  const row = page.getByRole("row").filter({ hasText: leaver });
  await expect(row.getByRole("link", { name: /^Secrets they know: / })).toHaveAttribute(
    "href",
    `/audit-log/known?person=${id}`,
  );
  await row.getByRole("button", { name: /^Remove/ }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Remove" }).click();
  await page.getByRole("button", { name: "See what to change" }).click();

  await expect(page.getByLabel("Who")).toHaveValue(id);
  const known = page.getByRole("region", { name: "Secrets they know" });
  await expect(known).toContainText("2 of 2 still have the value they knew.");
  await expect(known.getByText("To change")).toHaveCount(2);
  await expect(known).not.toContainText("Never opened");

  const change = await request.patch(`${API_BASE}/vaults/${vault}/secrets/${opened}`, {
    headers: await ownerHeaders(),
    data: { fields: { password: "a-new-value" } },
  });
  expect(change.status()).toBe(200);
  await page.reload();
  await expect(known).toContainText("1 of 2 still has the value they knew.");
  await expect(known.getByRole("listitem").filter({ hasText: "Prod DB" })).toContainText("Changed");

  // One that's no longer used has nothing to change.
  await known.getByRole("button", { name: "Mark Retired as done" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Mark as done" }).click();
  await expect(known).toContainText("Nothing left to change.");
});
