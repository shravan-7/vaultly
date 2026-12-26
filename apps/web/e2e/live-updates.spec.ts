import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  joinWorkspace,
  messages,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
  userId,
} from "./support";

/**
 * Slice 10.5 against the live stack: what others do shows up in an open page
 * without a reload. The pages also poll once a minute, so everything here is
 * expected well before that.
 */
const SOON = { timeout: 15_000 };

const asOwner = async (request: APIRequestContext, owner: string) => ({
  Authorization: `Bearer ${await apiToken(request, owner)}`,
});

/** Opens a page and waits until it hears changes: that page, not the one before it. */
async function openLive(page: Page, path: string) {
  let there = false;
  const live = page.waitForResponse(
    (r) => there && r.url().endsWith("/events") && r.status() === 200,
  );
  await page.goto(path, { waitUntil: "commit" });
  there = true;
  await live;
}

test("others' changes and notifications appear by themselves", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Live Co");
  const admin = await joinWorkspace(request, owner, ws, "admin");
  await signInForFeatureTest(page, admin);
  await openLive(page, "/vaults");
  await expect(page.getByRole("link", { name: /Brand new/ })).toHaveCount(0);

  await seedVault(request, owner, ws, "Brand new");
  await expect(page.getByRole("link", { name: /Brand new/ }).first()).toBeVisible(SOON);

  const changed = await request.patch(
    `${API_BASE}/workspaces/${ws}/members/${await userId(request, admin)}/role`,
    { data: { role: "member" }, headers: await asOwner(request, owner) },
  );
  expect(changed.status(), await changed.text()).toBe(200);
  await expect(page.getByRole("button", { name: "Notifications, 1 unread" })).toBeVisible(SOON);
  // A member opens only what they're granted (Slice 3.1).
  await expect(page.getByRole("listitem").filter({ hasText: "Brand new" })).toContainText(
    "Request access",
    SOON,
  );
});

test("someone removed is told at once, on a page they left alone", async ({ page, request }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Leaving Co");
  const member = await joinWorkspace(request, owner, ws, "member");
  await signInForFeatureTest(page, member);
  await openLive(page, "/vaults");

  const removed = await request.delete(
    `${API_BASE}/workspaces/${ws}/members/${await userId(request, member)}`,
    { headers: await asOwner(request, owner) },
  );
  expect(removed.status(), await removed.text()).toBe(200);
  await expect(messages(page)).toContainText("You no longer have access to Leaving Co", SOON);
});

test("without the stream the app works, and catches up when it's back", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Offline Co");
  const admin = await joinWorkspace(request, owner, ws, "admin");
  await seedVault(request, owner, ws, "Before");
  await page.route("**/events", (route) => route.abort());
  await signInForFeatureTest(page, admin);
  await page.goto("/vaults");
  await expect(page.getByRole("link", { name: /Before/ }).first()).toBeVisible();

  // Streamed or not, this one's change isn't heard: the stream comes later.
  await seedVault(request, owner, ws, "Meanwhile");
  await page.unroute("**/events");
  await page.waitForResponse((r) => r.url().endsWith("/events") && r.status() === 200);
  await expect(page.getByRole("link", { name: /Meanwhile/ }).first()).toBeVisible(SOON);
  await seedVault(request, owner, ws, "After");
  await expect(page.getByRole("link", { name: /After/ }).first()).toBeVisible(SOON);
});

test("a page asks for its data once, though its stream opens", async ({ page, request }) => {
  const owner = await registerUser(request);
  await seedWorkspace(request, owner, "Once Co");
  await signInForFeatureTest(page, owner);
  await page.goto("about:blank"); // the page signing in led to asks for things too
  const asked = new Map<string, number>();
  page.on("request", (r) => {
    const url = r.url();
    if (r.method() !== "GET" || !url.startsWith(API_BASE) || url.endsWith("/events")) return;
    asked.set(url, (asked.get(url) ?? 0) + 1);
  });
  // Late enough that the sidebar has its counts before the page starts.
  await page.route("**/auth/oauth/accounts", async (route) => {
    await new Promise((resolve) => setTimeout(resolve, 300));
    await route.continue();
  });
  await openLive(page, "/dashboard");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  await page.waitForLoadState("load");
  await page.waitForTimeout(1_500); // what the stream would have asked for again
  expect(asked.size).toBeGreaterThan(3);
  expect([...asked].filter(([, times]) => times > 1)).toEqual([]);
});
