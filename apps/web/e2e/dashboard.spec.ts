import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  execE2eSql,
  grantVaultAccess,
  joinWorkspace,
  readClipboard,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
  userId,
} from "./support";

/**
 * The dashboard (Slice 7.5, ADR-093) against the live stack: each role sees
 * only what it and its vaults allow, and acts on it in place.
 */

async function seedSecret(
  request: APIRequestContext,
  owner: string,
  ws: string,
  vault: string,
  label: string,
): Promise<void> {
  const res = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
    data: {
      type: "password",
      label,
      fields: { password: "hunter2-hunter2" },
      expiresAt: new Date(Date.now() + 3 * 86_400_000).toISOString(),
    },
    headers: { Authorization: `Bearer ${await apiToken(request, owner)}`, "X-Workspace-ID": ws },
  });
  expect(res.status(), await res.text()).toBe(201);
}

const count = (page: Page, name: string) =>
  page.getByRole("list", { name: "Counts" }).getByRole("link", { name, exact: true });
const card = (page: Page, name: string) => page.getByRole("region", { name, exact: true });

test("whoever runs the workspace decides from the dashboard; a viewer sees their own", async ({
  browser,
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Dashboard Co");
  const production = await seedVault(request, owner, ws, "Production");
  const staging = await seedVault(request, owner, ws, "Staging");
  await seedSecret(request, owner, ws, production, "Prod DB");
  await seedSecret(request, owner, ws, staging, "Staging DB");
  const admin = await joinWorkspace(request, owner, ws, "admin");
  const viewer = await joinWorkspace(request, owner, ws, "viewer", { twoFactor: false });
  await grantVaultAccess(request, owner, ws, staging, viewer);
  const asked = await request.post(`${API_BASE}/access-requests`, {
    data: { vaultId: production, message: "For the audit" },
    headers: { Authorization: `Bearer ${await apiToken(request, viewer)}`, "X-Workspace-ID": ws },
  });
  expect(asked.status(), await asked.text()).toBe(201);

  // The viewer: one vault's secrets, what they asked for, nothing to decide.
  const context = await browser.newContext();
  const viewerPage = await context.newPage();
  await signInForFeatureTest(viewerPage, viewer);
  await viewerPage.goto("/dashboard");
  await expect(count(viewerPage, "1 secret")).toBeVisible();
  await expect(count(viewerPage, "2 vaults")).toBeVisible();
  const access = card(viewerPage, "Your access");
  await expect(access.getByText("waiting")).toBeVisible();
  await expect(access.getByRole("link", { name: "Staging" })).toBeVisible();
  const theirs = card(viewerPage, "Needs you");
  await expect(theirs.getByRole("link", { name: "Staging DB" })).toBeVisible();
  await expect(theirs.getByText("Prod DB")).toHaveCount(0);
  await expect(theirs.getByRole("button")).toHaveCount(0);
  await expect(card(viewerPage, "Your account").getByText("No second factor")).toBeVisible();
  for (const hidden of ["Security", "Recent activity"]) {
    await expect(card(viewerPage, hidden)).toHaveCount(0);
  }
  await expect(viewerPage.getByRole("button", { name: "New secret" })).toHaveCount(0);
  // Nothing failed to load: a viewer isn't asked for links it can't list.
  await expect(viewerPage.getByText(/Couldn.t load/)).toHaveCount(0);

  // The admin approves it, and puts an expiry off, without leaving the page.
  await signInForFeatureTest(page, admin);
  await page.goto("/dashboard");
  await expect(count(page, "2 secrets")).toBeVisible();
  const needs = card(page, "Needs you");
  await expect(needs.getByText("3 open")).toBeVisible();
  await expect(needs.getByText(/For the audit/)).toBeVisible();
  await needs.getByRole("button", { name: /^Approve/ }).click();
  await page.getByRole("dialog").getByRole("button", { name: "Approve" }).click();
  await expect(needs.getByText("2 open")).toBeVisible();
  await needs.getByRole("button", { name: "Extend Prod DB" }).click();
  await page.getByRole("dialog").getByRole("button", { name: "30 days" }).click();
  await expect(needs.getByText("1 open")).toBeVisible();
  await expect(needs.getByText("Prod DB")).toHaveCount(0);
  await expect(
    card(page, "Recent activity").getByText(/^approved .* request to open/),
  ).toBeVisible();

  // The security part counts, and looks at values only when asked.
  const security = card(page, "Security");
  await expect(security.getByText("2 of 3")).toBeVisible();
  await expect(security.getByText("You haven't checked yet")).toBeVisible();
  await security.getByRole("button", { name: "Check now" }).click();
  await expect(security.getByText("0 weak, 2 reused")).toBeVisible();

  // The chart counts the two secrets added, not an expiry put off, and switches what and how long.
  const activity = card(page, "Activity");
  const day = activity.getByRole("table").getByRole("row").last();
  await expect(activity.getByRole("button", { name: /^Opened 0/ })).toBeVisible();
  await activity.getByRole("button", { name: /^Added or changed 2/ }).click();
  await expect(day.getByRole("cell")).toHaveText("2");
  await expect(activity.getByText(/^Busiest day, .*: added or changed 2 times$/)).toBeVisible();
  // The page ends where its content does, however many days the chart's hidden table has.
  await activity.getByRole("button", { name: "90 days" }).click();
  await expect(activity.getByRole("table").getByRole("row")).toHaveCount(91);
  const pastTheEnd = () =>
    page.evaluate(() => document.documentElement.scrollHeight - document.body.offsetHeight);
  expect(await pastTheEnd()).toBe(0);
  await activity.getByRole("button", { name: "7 days" }).click();
  await expect(activity.getByRole("table").getByRole("row")).toHaveCount(8);

  // What comes next. The expiry just put off is past the 30 days.
  await page.reload();
  const next = card(page, "Next 30 days");
  await expect(next.getByRole("list", { name: "Expires" }).getByRole("link")).toHaveCount(1);
  await expect(next.getByRole("list", { name: "Access ends" }).getByRole("link")).toHaveText(
    /Production/,
  );

  // One secret, and three who can open it: the owner, the admin, and the viewer let into both.
  const reach = card(page, "Vaults").getByRole("row", { name: /^Production/ });
  await expect(reach.getByRole("cell")).toHaveText(["1", "3", "0"]);
  await expect(card(page, "Worth a look").getByText(/^Nothing stands out/)).toBeVisible();
  await expect(card(page, "Most opened").getByText(/^Nobody has opened/)).toBeVisible();

  // The viewer's page follows by itself or on the next visit.
  await viewerPage.reload();
  await expect(count(viewerPage, "2 secrets")).toBeVisible();
  await context.close();
});

test("a member's dashboard has their secrets at hand and a way to add one", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Members Co");
  const vault = await seedVault(request, owner, ws, "Staging");
  const other = await seedVault(request, owner, ws, "Design");
  await seedSecret(request, owner, ws, vault, "Mail relay");
  const member = await joinWorkspace(request, owner, ws, "member", { twoFactor: false });
  await grantVaultAccess(request, owner, ws, vault, member);
  await grantVaultAccess(request, owner, ws, other, member);

  const clipboard = await readClipboard(page);
  await signInForFeatureTest(page, member);
  await page.goto("/dashboard");
  await expect(page.getByText(/^The secrets you open show up here/)).toBeVisible();
  await card(page, "Needs you").getByRole("link", { name: "Mail relay", exact: true }).click();
  await page.getByRole("button", { name: "Copy Password" }).click();
  await page.getByRole("link", { name: "Home", exact: true }).first().click();
  await card(page, "Recently opened")
    .getByRole("button", { name: "Copy password of Mail relay" })
    .click();
  await expect.poll(clipboard).toBe("hunter2-hunter2");

  await page.getByRole("link", { name: "New secret" }).click();
  await page.waitForURL("**/secrets/new");
  await page.goBack();
  await page.getByRole("button", { name: "Find a secret or a vault" }).click();
  await expect(page.getByRole("combobox")).toBeFocused();
  // What was opened last is there before anything is typed, and copies from there.
  await page.evaluate(() => navigator.clipboard.writeText(""));
  await expect(page.getByRole("option", { name: /Mail relay/ })).toHaveAttribute(
    "aria-selected",
    "true",
  );
  await page.keyboard.press("ControlOrMeta+c");
  await expect.poll(clipboard).toBe("hunter2-hunter2");
});

test("coming back to the dashboard shows counts changed elsewhere", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Fresh Counts Co");
  const vault = await seedVault(request, owner, ws, "Production");
  await signInForFeatureTest(page, owner);
  await page.goto("/dashboard");
  await expect(count(page, "0 secrets")).toBeVisible();

  // Added elsewhere, then back through the app (no reload): the count follows.
  await seedSecret(request, owner, ws, vault, "Fresh DB");
  await count(page, "1 vault").click();
  await page.waitForURL("**/vaults");
  await page.goBack();
  await page.waitForURL("**/dashboard");
  await expect(count(page, "1 secret")).toBeVisible();
});

test("what stands out says why, and leads to it", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Insights Co");
  const vault = await seedVault(request, owner, ws, "Payments");
  await seedSecret(request, owner, ws, vault, "Card processor");
  await seedSecret(request, owner, ws, vault, "Old pager");
  const admin = await joinWorkspace(request, owner, ws, "admin");
  const adminId = await userId(request, admin);
  // Thirty secrets opened yesterday; and one made 100 days ago, which the log
  // goes back to and has nothing on since.
  execE2eSql(
    `INSERT INTO audit_logs (workspace_id, actor_id, actor_email, action, resource_type, resource_id, created_at)
     SELECT '${ws}', '${adminId}', '${admin}', 'secret.viewed', 'secret',
            CASE g WHEN 1 THEN (SELECT id FROM secrets WHERE workspace_id = '${ws}' AND label = 'Card processor') ELSE gen_random_uuid() END,
            now() - interval '1 day'
     FROM generate_series(1, 30) g`,
  );
  execE2eSql(
    `INSERT INTO audit_logs (workspace_id, action, resource_type, created_at) VALUES ('${ws}', 'workspace.renamed', 'workspace', now() - interval '100 days')`,
  );
  execE2eSql(
    `UPDATE secrets SET created_at = now() - interval '100 days' WHERE workspace_id = '${ws}' AND label = 'Old pager'`,
  );
  execE2eSql(
    `WITH allowed AS (SELECT set_config('vaultly.audit_purge', 'on', true))
     DELETE FROM audit_logs USING allowed WHERE workspace_id = '${ws}' AND action = 'secret.created' AND resource_label = 'Old pager'`,
  );

  await signInForFeatureTest(page, owner);
  await page.goto("/dashboard");
  const look = card(page, "Worth a look");
  await expect(look.getByText(/^[^:]* opened 30 secrets$/)).toBeVisible();
  await expect(look.getByText(/They rarely open any\.$/)).toBeVisible();
  await look.getByRole("button", { name: "See them" }).click();
  await expect(page.getByRole("dialog").getByRole("link", { name: "Old pager" })).toBeVisible();
  await expect(page.getByRole("dialog").getByRole("link")).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(
    card(page, "Most opened").getByRole("link", { name: "Card processor" }),
  ).toBeVisible();

  await look.getByRole("link", { name: /^See what/ }).click();
  await expect(page).toHaveURL(new RegExp(`/audit-log\\?actor=${adminId}&from=.*&to=`));
  await expect(
    page.getByRole("region", { name: "Audit log entries" }).getByRole("listitem"),
  ).toHaveCount(30);
});
