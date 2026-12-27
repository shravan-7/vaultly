import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  joinWorkspace,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/** What the page audit found: pages that moved as they loaded, and rows too wide for a phone. */
test("Home comes in at once, and a phone never scrolls sideways", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Steady Co");
  const vaultId = await seedVault(request, owner, ws, "Production");
  const member = await joinWorkspace(request, owner, ws, "member");
  const headers = {
    Authorization: `Bearer ${await apiToken(request, owner)}`,
    "X-Workspace-ID": ws,
  };
  const label = "Production PostgreSQL credentials for the orders and invoicing services";
  const made = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
    headers,
    data: { type: "api_key", label, fields: { key: "k-123" } },
  });
  expect(made.status(), await made.text()).toBe(201);
  const secretId = ((await made.json()) as { data: { id: string } }).data.id;
  const asked = await request.post(`${API_BASE}/access-requests`, {
    headers: { ...headers, Authorization: `Bearer ${await apiToken(request, member)}` },
    data: { vaultId },
  });
  expect(asked.status(), await asked.text()).toBe(201);

  await page.setViewportSize({ width: 320, height: 700 });
  await signInForFeatureTest(page, owner);

  // Nothing below the slowest part shows until that part is there.
  let answer = () => {};
  const held = new Promise<void>((resolve) => (answer = resolve));
  await page.route("**/secrets/at-hand", async (route) => {
    await held;
    await route.continue();
  });
  await page.goto("/dashboard");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Needs you" })).toBeHidden();
  answer();
  await expect(page.getByRole("heading", { name: "Needs you" })).toBeVisible();

  const secret = `/vaults/${vaultId}/secrets/${secretId}`;
  for (const [path, heading] of [
    ["/access-requests", "Access requests"],
    ["/share-links", "Share links"],
    ["/access", "Access"],
    ["/secrets", "All secrets"],
    ["/settings/members", "Members"],
    [secret, label],
    [`${secret}/edit`, `Edit ${label}`],
  ] as const) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1, name: heading, exact: true })).toBeVisible();
    await expect(page.locator('main [aria-busy="true"]')).toHaveCount(0);
    const over = await page.evaluate(
      () => document.documentElement.scrollWidth - document.documentElement.clientWidth,
    );
    expect(over, path).toBe(0);
  }

  // The way back up stays readable beside a long name.
  const trail = page.getByRole("navigation", { name: "Breadcrumb" });
  for (const name of ["Vaults", "Production"]) {
    const link = trail.getByRole("link", { name, exact: true });
    expect(await link.evaluate((el) => el.scrollWidth <= el.clientWidth + 1), name).toBe(true);
  }
});

test("a member's own requests don't count as waiting on them", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Count Co");
  const vaultId = await seedVault(request, owner, ws, "Finance");
  const member = await joinWorkspace(request, owner, ws, "member");
  const asked = await request.post(`${API_BASE}/access-requests`, {
    headers: {
      Authorization: `Bearer ${await apiToken(request, member)}`,
      "X-Workspace-ID": ws,
    },
    data: { vaultId },
  });
  expect(asked.status(), await asked.text()).toBe(201);

  await signInForFeatureTest(page, member);
  await page.goto("/access-requests");
  await expect(page.getByRole("list", { name: "My requests" })).toContainText("Finance");
  const main = page.getByRole("navigation", { name: "Main" });
  await expect(main.getByRole("link", { name: "Sharing", exact: true })).toBeVisible();
});
