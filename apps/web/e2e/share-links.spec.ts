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
  return {
    secretUrl: `/vaults/${vaultId}/secrets/${secretId}`,
    email,
    vaultId,
    secretId,
    ws,
    token,
  };
}

/** Create a link from the secret page; returns its URL (shown once). */
async function createLink(
  page: Page,
  options: {
    views: string;
    password?: string;
    notify?: boolean;
    /** Who it's for. */
    recipient?: string;
    /** A custom expiry, as yyyy-mm-ddThh:mm local time. */
    customAt?: string;
    /** The version to share, as the select's label. */
    version?: string;
  },
) {
  await page.getByRole("button", { name: "Share", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: /^Share / });
  if (options.recipient) await dialog.getByLabel(/^Who is it for/).fill(options.recipient);
  if (options.customAt) {
    await dialog.getByRole("radio", { name: "Custom" }).click();
    await dialog.getByLabel("Expires at").fill(options.customAt);
  } else {
    await dialog.getByRole("radio", { name: "24 hours" }).click();
  }
  if (options.version) await dialog.getByLabel("Version").selectOption({ label: options.version });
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
  expect(url).toMatch(/\/share#[0-9a-f]{64}$/);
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
  await expect(visitor.getByRole("heading", { name: "This link has been used up" })).toBeVisible();
  await recipient.close();

  // The owner sees it spent, and the opening in the audit log.
  await page.goto("/share-links");
  await page.getByRole("button", { name: "Used up", exact: true }).click();
  await expect(page.getByRole("listitem").filter({ hasText: "Orders DB" })).toContainText(
    "1 of 1 view",
  );
  await page.goto("/audit-log");
  await page.getByLabel("Action").selectOption("share_link.viewed");
  const row = page.getByRole("region", { name: "Audit log entries" }).getByRole("listitem").first();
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
  const url = await createLink(page, { views: "", notify: true, recipient: "Dana" });

  const recipient = await browser.newContext({
    userAgent: "Mozilla/5.0 (X11; Linux x86_64; rv:130.0) Gecko/20100101 Firefox/130.0",
  });
  const visitor = await recipient.newPage();
  await visitor.goto(url);
  await visitor.getByRole("button", { name: "Open the secret" }).click();
  await expect(visitor.getByText("shared-pw-value", { exact: true })).toBeVisible();
  // The recipient's page says nothing about who is looking, or who it's for.
  await expect(visitor.getByText("Dana")).toHaveCount(0);
  await expect(visitor.getByText("Firefox")).toHaveCount(0);
  await recipient.close();

  // The email names the secret and browser, and carries neither the link nor its token.
  const mail = await readEmail(request, email, "share link you made was opened");
  expect(mail).toContain("Orders DB");
  expect(mail).toContain("Firefox on Linux");
  expect(mail).not.toContain(new URL(url).hash.slice(1));
  expect(mail).not.toContain("shared-pw-value");

  // The view is in the link's detail.
  await page.goto("/share-links");
  const row = page.getByRole("listitem").filter({ hasText: "Orders DB" });
  await expect(row).toContainText("1 view");
  await expect(row).toContainText("For Dana");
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
    "Revoked",
  );
});

test("a link shares an older version with a custom expiry, and says who sent it", async ({
  page,
  request,
  browser,
}) => {
  const { secretUrl, vaultId, secretId, ws, token } = await seedSecret(page, request);
  const edit = await request.patch(`${API_BASE}/vaults/${vaultId}/secrets/${secretId}`, {
    headers: { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws },
    data: { fields: { host: "db.example.test", password: "rotated-pw-value" } },
  });
  expect(edit.status()).toBe(200);
  await page.goto(secretUrl);

  // Four days ahead, local time.
  const at = new Date(Date.now() + 4 * 86_400_000);
  const pad = (n: number) => String(n).padStart(2, "0");
  const customAt = `${at.getFullYear()}-${pad(at.getMonth() + 1)}-${pad(at.getDate())}T${pad(at.getHours())}:${pad(at.getMinutes())}`;
  await page.getByRole("button", { name: "Share", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: /^Share / });
  await dialog.getByRole("radio", { name: "Custom" }).click();
  // Past the 30-day limit is refused before anything is sent.
  await dialog.getByLabel("Expires at").fill("2099-01-01T10:00");
  await dialog.getByRole("button", { name: "Create link" }).click();
  await expect(dialog.getByRole("alert")).toHaveText(/at most 30 days/);
  await dialog.getByRole("button", { name: "Cancel" }).click();

  const url = await createLink(page, { views: "", customAt, version: "v1" });

  const recipient = await browser.newContext();
  const visitor = await recipient.newPage();
  await visitor.goto(url);
  await expect(visitor.getByText(/^Shared by .+ from Acme/)).toBeVisible();
  await visitor.getByRole("button", { name: "Open the secret" }).click();
  await expect(visitor.getByText("shared-pw-value", { exact: true })).toBeVisible();
  await expect(visitor.getByText("rotated-pw-value")).toHaveCount(0);
  await recipient.close();

  // The list shows the version and the expiry days ahead.
  await page.goto("/share-links");
  const row = page.getByRole("listitem").filter({ hasText: "Orders DB" });
  await expect(row).toContainText("Version 1");
  await expect(row).toContainText("in 4 days");

  // Found by the secret or by who made it; and another is made from here.
  const find = page.getByLabel("Find a link");
  await find.fill("nothing like it");
  await expect(page.getByText("No link matches.")).toBeVisible();
  await find.fill("orders");
  await expect(row).toHaveCount(1);
  await page.getByRole("button", { name: "New link" }).click();
  const which = page.getByRole("dialog", { name: "New link" });
  await which.getByLabel("Secret", { exact: true }).fill("orders");
  await which.getByRole("button", { name: /Orders DB/ }).click();
  await expect(page.getByRole("dialog").getByLabel("View limit")).toBeVisible();
});
