import { expect, test, type Page } from "@playwright/test";
import {
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
  toggleFilter,
} from "./support";

/**
 * Slice 1.4 against the live API: every secret type is created through the
 * UI, listed without its values, and revealed on request; editing values
 * creates a new version; filters and the trash work.
 */

interface Case {
  typeLabel: string;
  label: string;
  fields: Record<string, string>;
}

const CASES: Case[] = [
  {
    typeLabel: "Password",
    label: "Admin login",
    fields: { Username: "admin", Password: "pw-e2e-plain-1", URL: "https://admin.test" },
  },
  {
    typeLabel: "API key",
    label: "Stripe key",
    fields: { Service: "Stripe", Key: "sk_live_e2e_plain_2" },
  },
  {
    typeLabel: "Environment file",
    label: "Staging env",
    fields: { Content: "DATABASE_URL=postgres://e2e_plain_3" },
  },
  {
    typeLabel: "SSH key",
    label: "Bastion",
    fields: { "Private key": "-----BEGIN KEY----- e2e_plain_4", Host: "10.0.0.1" },
  },
  {
    typeLabel: "Database credential",
    label: "Orders DB",
    fields: { Host: "db.test", Password: "e2e_plain_5" },
  },
];

async function createSecret(page: Page, vaultUrl: string, c: Case, tags: string[] = []) {
  await page.goto(vaultUrl);
  await page.getByRole("link", { name: "New secret" }).first().click();
  await page.getByRole("listitem").filter({ hasText: c.typeLabel }).first().click();
  await page.getByLabel("Label").fill(c.label);
  for (const tag of tags) {
    await page.getByLabel("Tags").fill(tag);
    await page.getByLabel("Tags").press("Enter");
  }
  for (const [field, value] of Object.entries(c.fields)) {
    await page.getByLabel(new RegExp(`^${field}( \\(optional\\))?$`)).fill(value);
  }
  await page.getByRole("button", { name: "Store secret" }).click();
  await page.waitForURL(/\/secrets\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { name: c.label })).toBeVisible();
}

test("all five secret types: store, list without values, reveal", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  const vaultUrl = `/vaults/${vaultId}`;
  await signInForFeatureTest(page, email);

  await page.goto(vaultUrl);
  await expect(page.getByRole("heading", { name: "No secrets yet" })).toBeVisible();

  for (const c of CASES) {
    await createSecret(page, vaultUrl, c, c.typeLabel === "API key" ? ["billing"] : []);

    // Sealed until revealed: no value on the page.
    const secretValue = Object.values(c.fields).find((v) => v.includes("plain")) ?? "";
    expect(secretValue).not.toBe("");
    await expect(page.getByText(secretValue)).toHaveCount(0);
    // The successful GET: not its CORS preflight (an OPTIONS to the same
    // URL), and not a 401 when the short-lived E2E access token expired just
    // then, which the app answers by refreshing and retrying.
    const reveal = page.waitForResponse(
      (res) => res.url().includes("reveal=true") && res.request().method() === "GET" && res.ok(),
    );
    await page.getByRole("button", { name: "Reveal" }).click();
    expect((await reveal).headers()["cache-control"]).toBe("no-store");
    for (const value of Object.values(c.fields)) {
      await expect(page.getByText(value, { exact: true })).toBeVisible();
    }
    await page.getByRole("button", { name: "Hide" }).click();
    await expect(page.getByText(secretValue)).toHaveCount(0);
  }

  // The vault lists all five, values nowhere on the page.
  await page.goto(vaultUrl);
  const rows = page.getByRole("region", { name: "Secrets" }).getByRole("listitem");
  await expect(rows).toHaveCount(5);
  const html = await page.content();
  for (const c of CASES) {
    for (const value of Object.values(c.fields)) {
      if (value.includes("plain")) expect(html).not.toContain(value);
    }
  }

  // Filters: type, and clicking a tag chip.
  await toggleFilter(page, "SSH key");
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText("Bastion");
  await toggleFilter(page, "SSH key");
  await page.getByRole("button", { name: "Filter by tag billing" }).click();
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText("Stripe key");
  await page.getByRole("button", { name: "Remove filter #billing" }).click();
  await expect(rows).toHaveCount(5);
  await page.getByLabel("Search secrets").fill("orders");
  await expect(rows).toHaveCount(1);
});

test("a message can be read, and doesn't cover the page", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  await signInForFeatureTest(page, email);
  await createSecret(page, `/vaults/${vaultId}`, {
    typeLabel: "Password",
    label: "Router",
    fields: { Password: "e2e_plain_6" },
  });

  await page.route(/\/secrets\/[0-9a-f-]{36}\?reveal=true/, (route) => route.abort());
  await page.getByRole("button", { name: "Reveal" }).click();
  // The first is the one on screen; screen readers get a copy.
  const message = page.getByText("Couldn't reveal the secret").first();
  await expect(message).toBeAttached();
  // Playwright's own "visible" counts something at opacity 0.
  await expect
    .poll(() => message.evaluate((el) => el.checkVisibility({ opacityProperty: true })))
    .toBe(true);

  // The page behind it still takes clicks while the message is there.
  await page.getByRole("link", { name: "Edit", exact: true }).click({ timeout: 2_000 });
  await expect(page).toHaveURL(/\/edit$/);
});

test("editing values creates a new version; delete moves to trash", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  const vaultUrl = `/vaults/${vaultId}`;
  await signInForFeatureTest(page, email);

  const [passwordCase] = CASES;
  if (!passwordCase) throw new Error("no cases");
  await createSecret(page, vaultUrl, passwordCase);
  await expect(page.getByText(/^Version$/).locator("..")).toContainText("1");

  // Metadata-only edit: same version.
  await page.getByRole("link", { name: "Edit" }).click();
  await expect(page.getByLabel(/^Password/)).toHaveValue("pw-e2e-plain-1");
  await page.getByLabel("Label").fill("Admin login (main)");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByRole("heading", { name: "Admin login (main)" })).toBeVisible();
  await expect(page.getByText(/^Version$/).locator("..")).toContainText("1");

  // New values: version 2, and reveal shows them.
  await page.getByRole("link", { name: "Edit" }).click();
  await page.getByLabel(/^Password/).fill("pw-rotated-2");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("New values saved as version 2.")).toBeVisible();
  await expect(page.getByText(/^Version$/).locator("..")).toContainText("2");
  await page.getByRole("button", { name: "Reveal" }).click();
  await expect(page.getByText("pw-rotated-2", { exact: true })).toBeVisible();

  // Delete moves it to the trash.
  await page.getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("menuitem", { name: "Delete" }).click();
  await page
    .getByRole("dialog", { name: /Move .* to the trash\?/ })
    .getByRole("button", { name: "Move to trash" })
    .click();
  await page.waitForURL(new RegExp(`${vaultUrl}$`));
  await expect(page.getByRole("heading", { name: "No secrets yet" })).toBeVisible();
});
