import { expect, test, type Page } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  readEmail,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/**
 * Slice 1.8 against the live API: the owner shares a secret from its page,
 * and someone with no Vaultly account (a separate, signed-out browser
 * context) opens it, within its view limit, password and revocation.
 */

async function seedSecret(page: Page, request: Parameters<typeof seedWorkspace>[0]) {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  const token = await apiToken(request, email);
  const res = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
    headers: { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws },
    data: {
      type: "db_credential",
      label: "Orders DB",
      fields: { host: "db.example.test", password: "shared-pw-value" },
    },
  });
  expect(res.status()).toBe(201);
  const secretId = ((await res.json()) as { data: { id: string } }).data.id;
  await signInForFeatureTest(page, email);
  return { secretUrl: `/vaults/${vaultId}/secrets/${secretId}`, email };
}

/** Create a link from the secret page; returns its URL (shown once). */
async function createLink(
  page: Page,
  options: { views: string; password?: string; notify?: boolean },
) {
  await page.getByRole("button", { name: "Share", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: /^Share / });
  await dialog.getByRole("radio", { name: "24 hours" }).click();
  await dialog.getByLabel("View limit").selectOption(options.views);
  if (options.password) {
    // Too short is caught before anything is sent.
    await dialog.getByLabel(/^Password/).fill("short");
    await dialog.getByRole("button", { name: "Create link" }).click();
    await expect(dialog.getByRole("alert")).toHaveText(/at least 8 characters/);
    await dialog.getByLabel(/^Password/).fill(options.password);
  }
  if (options.notify) await dialog.getByLabel("Email me when it's opened").check();
  await dialog.getByRole("button", { name: "Create link" }).click();
  const ready = page.getByRole("dialog", { name: "Share link ready" });
  const url = (await ready.getByLabel("Share link").textContent()) ?? "";
  expect(url).toMatch(/\/share\/[0-9a-f]{64}$/);
  await ready.getByRole("button", { name: "Done" }).click();
  return url;
}

test("a one-view link opens once without an account, then is spent", async ({
  page,
  request,
  browser,
}) => {
  const { secretUrl } = await seedSecret(page, request);
  await page.goto(secretUrl);
  const url = await createLink(page, { views: "1" });
  await expect(
    page.getByRole("region", { name: "Active share links" }).getByRole("listitem"),
  ).toHaveCount(1);

  // A recipient with no session.
  const recipient = await browser.newContext();
  const visitor = await recipient.newPage();
  await visitor.goto(url);
  await expect(visitor.getByRole("heading", { name: "Orders DB" })).toBeVisible();
  await expect(visitor.getByText("1 view left", { exact: false })).toBeVisible();
  await expect(visitor.getByText("shared-pw-value")).toHaveCount(0);
  await visitor.reload(); // looking twice spends nothing
  await visitor.getByRole("button", { name: "Open the secret" }).click();
  await expect(visitor.getByText("shared-pw-value", { exact: true })).toBeVisible();
  await expect(visitor.getByText("db.example.test", { exact: true })).toBeVisible();

  await visitor.reload();
  await expect(visitor.getByRole("heading", { name: "No views left" })).toBeVisible();
  await recipient.close();

  // The owner sees it spent, and the opening in the audit log.
  await page.goto("/share-links");
  await page.getByRole("button", { name: "Used up", exact: true }).click();
  await expect(page.getByRole("listitem").filter({ hasText: "Orders DB" })).toContainText(
    "exhausted",
  );
  await page.goto("/audit-log");
  await page.getByLabel("Action").selectOption("share_link.viewed");
  const row = page.getByRole("table", { name: "Audit log entries" }).getByRole("row").nth(1);
  await expect(row).toContainText("share link recipient");
  await expect(row).toContainText("view 1 of 1");
});

test("a password-protected link needs its password; revoking ends it", async ({
  page,
  request,
  browser,
}) => {
  const { secretUrl } = await seedSecret(page, request);
  await page.goto(secretUrl);
  const url = await createLink(page, { views: "", password: "correct horse" });

  const recipient = await browser.newContext();
  const visitor = await recipient.newPage();
  await visitor.goto(url);
  // Until it's unlocked, the link doesn't say what it holds.
  await expect(visitor.getByRole("heading", { name: "A protected secret" })).toBeVisible();
  await expect(visitor.getByText("Orders DB")).toHaveCount(0);
  const open = visitor.getByRole("button", { name: "Open the secret" });
  await expect(open).toBeDisabled();
  await visitor.getByLabel("Password").fill("wrong guess");
  await open.click();
  await expect(visitor.getByText("That password isn't right.")).toBeVisible();
  await expect(visitor.getByText("shared-pw-value")).toHaveCount(0);
  await visitor.getByLabel("Password").fill("correct horse");
  await open.click();
  await expect(visitor.getByText("shared-pw-value", { exact: true })).toBeVisible();
  await expect(visitor.getByRole("heading", { name: "Orders DB" })).toBeVisible();

  // Revoke from the secret page: the link stops working at once.
  await page.goto(secretUrl);
  await page
    .getByRole("region", { name: "Active share links" })
    .getByRole("button", { name: /^Revoke link/ })
    .click();
  await page
    .getByRole("dialog", { name: "Revoke this link?" })
    .getByRole("button", { name: "Revoke link" })
    .click();
  await expect(page.getByText("Not shared.")).toBeVisible();

  await visitor.reload();
  await expect(visitor.getByRole("heading", { name: "This link has expired" })).toBeVisible();
  await recipient.close();
});

test("the creator sees who opened a link, and is emailed when it opens", async ({
  page,
  request,
  browser,
}) => {
  const { secretUrl, email } = await seedSecret(page, request);
  await page.goto(secretUrl);
  const url = await createLink(page, { views: "", notify: true });

  const recipient = await browser.newContext({
    userAgent: "Mozilla/5.0 (X11; Linux x86_64; rv:130.0) Gecko/20100101 Firefox/130.0",
  });
  const visitor = await recipient.newPage();
  await visitor.goto(url);
  await visitor.getByRole("button", { name: "Open the secret" }).click();
  await expect(visitor.getByText("shared-pw-value", { exact: true })).toBeVisible();
  // The recipient's page says nothing about who is looking.
  await expect(visitor.getByText("Firefox")).toHaveCount(0);
  await recipient.close();

  // The email names the secret and browser, and carries neither the link nor its token.
  const mail = await readEmail(request, email, "share link you made was opened");
  expect(mail).toContain("Orders DB");
  expect(mail).toContain("Firefox on Linux");
  expect(mail).not.toContain(url.split("/share/")[1] ?? "no token");
  expect(mail).not.toContain("shared-pw-value");

  // The view is in the link's detail.
  await page.goto("/share-links");
  const row = page.getByRole("listitem").filter({ hasText: "Orders DB" });
  await expect(row).toContainText("1 view");
  await row.getByRole("button", { name: /^Details for link/ }).click();
  const sheet = page.getByRole("dialog", { name: "Share link" });
  await expect(sheet.getByText("Email on open")).toBeVisible();
  const history = sheet.getByRole("list", { name: "View history" });
  await expect(history.getByRole("listitem")).toHaveCount(1);
  await expect(history).toContainText("Firefox on Linux");

  // Revoke from the sheet.
  await sheet.getByRole("button", { name: "Revoke link" }).click();
  await page
    .getByRole("dialog", { name: "Revoke this link?" })
    .getByRole("button", { name: "Revoke link" })
    .click();
  await expect(sheet).toBeHidden();
  await page.getByRole("button", { name: "Revoked", exact: true }).click();
  await expect(page.getByRole("listitem").filter({ hasText: "Orders DB" })).toContainText(
    "revoked",
  );
});
