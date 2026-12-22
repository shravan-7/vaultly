import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  joinWorkspace,
  readEmail,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/**
 * Slice 3.3 against the live stack: a member's approved access runs out
 * while their vault page is open. The worker ends the grant and emails them,
 * the open page locks on its next request, their request reads Expired, and
 * they ask again.
 */
test("a short grant expires, the member is locked out and requests again", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Expiry Co");
  const vault = await seedVault(request, owner, ws, "Production");
  const ownerHeaders = {
    Authorization: `Bearer ${await apiToken(request, owner)}`,
    "X-Workspace-ID": ws,
  };
  const secret = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
    data: { type: "password", label: "Prod DB", fields: { password: "hunter2-hunter2" } },
    headers: ownerHeaders,
  });
  expect(secret.status(), await secret.text()).toBe(201);
  const member = await joinWorkspace(request, owner, ws, "member");

  // The member asks; the owner approves for a few seconds.
  const asked = await request.post(`${API_BASE}/access-requests`, {
    data: { vaultId: vault },
    headers: { Authorization: `Bearer ${await apiToken(request, member)}`, "X-Workspace-ID": ws },
  });
  expect(asked.status(), await asked.text()).toBe(201);
  const { id } = ((await asked.json()) as { data: { id: string } }).data;
  const approved = await request.post(`${API_BASE}/access-requests/${id}/approve`, {
    data: { expiresAt: new Date(Date.now() + 12_000).toISOString() },
    // Tokens are short here: the first one may have expired by now.
    headers: { ...ownerHeaders, Authorization: `Bearer ${await apiToken(request, owner)}` },
  });
  expect(approved.status(), await approved.text()).toBe(200);

  // In its last hour the vault list counts down (by the browser's clock,
  // which feature specs set a few minutes behind), and the vault opens.
  await signInForFeatureTest(page, member);
  await page.goto("/vaults");
  await expect(page.getByText(/^Expires in \d+ min$/)).toBeVisible();
  await page.goto(`/vaults/${vault}`);
  await expect(page.getByRole("link", { name: /Prod DB/ }).first()).toBeVisible();

  // Access runs out: the worker ends the grant and tells them.
  const text = await readEmail(request, member, "Your access to a Vaultly vault has ended");
  expect(text).toContain('"Production"');
  expect(text).toContain(`/vaults/${vault}`);

  // The page they left open finds out by itself: the worker publishes too
  // (Slice 10.5).
  await expect(page.getByText("Your access to this vault ended")).toBeVisible();

  // The worker marked the request expired.
  await page.goto("/access-requests");
  const mine = page.getByRole("list", { name: "My requests" });
  await expect(mine).toContainText("Expired");
  await expect(mine).toContainText("Access ended");

  // And they ask again from the locked vault.
  await page.goto(`/vaults/${vault}`);
  await page.getByRole("button", { name: "Request again" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Send request" }).click();
  await expect(page.getByText("Requested. An owner or admin will decide.")).toBeVisible();
});
