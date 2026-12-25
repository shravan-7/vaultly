import { expect, test } from "@playwright/test";
import { registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

/**
 * Slice 9.1 against the live API: a .env file is previewed (names, never
 * values; the bad line listed with its reason), then imported.
 */

const ENV = [
  "# checkout service",
  "DATABASE_URL=postgres://db/e2e_import_db",
  'STRIPE_KEY="sk_e2e_import_1"',
  "this line is wrong",
  "",
].join("\n");

test("import a .env file: preview, then one secret per variable", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  await signInForFeatureTest(page, email);

  await page.goto(`/vaults/${vaultId}`);
  await page.getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("menuitem", { name: "Import secrets" }).click();
  await expect(page.getByRole("heading", { name: "Import secrets" })).toBeVisible();

  await page.getByLabel(".env file").setInputFiles({
    name: "checkout.env",
    mimeType: "text/plain",
    buffer: Buffer.from(ENV),
  });

  // As one file: refused whole, because a line would break `vaultly env`.
  const problems = page.getByRole("list", { name: "Rows that won't be imported" });
  await expect(problems).toContainText("isn't NAME=value");
  await expect(page.getByRole("button", { name: "Import", exact: true })).toBeDisabled();

  await page.getByLabel("A secret per variable").check();
  const table = page.getByRole("table", { name: "Secrets to import" });
  await expect(table.getByRole("row")).toHaveCount(3); // header + 2
  await expect(table).toContainText("DATABASE_URL");
  await expect(table).toContainText("STRIPE_KEY");
  await expect(problems).toContainText("4");
  await expect(page.getByText("sk_e2e_import_1")).toHaveCount(0); // names, never values

  await page.getByRole("button", { name: "Import 2 secrets" }).click();
  await page.waitForURL(new RegExp(`/vaults/${vaultId}$`));
  await expect(page.getByText("Imported 2 secrets")).toBeVisible();
  const rows = page.getByRole("region", { name: "Secrets" }).getByRole("listitem");
  await expect(rows).toHaveCount(2);
  // Made in one transaction, so in no particular order.
  for (const name of ["DATABASE_URL", "STRIPE_KEY"]) {
    await expect(rows.filter({ hasText: name })).toHaveCount(1);
  }
});
