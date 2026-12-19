import { expect, test } from "@playwright/test";
import { registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

/**
 * Slice 9.2 against the live API: a secure note with custom fields, one of
 * them hidden, and the generator's passphrase mode.
 */

const COMBINATION = "e2e_combo_12-34-56\nturn twice";

test("a secure note with custom fields: stored, revealed, edited", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  await signInForFeatureTest(page, email);

  await page.goto(`/vaults/${vaultId}`);
  await page.getByRole("link", { name: "New secret" }).first().click();
  await page.getByRole("listitem").filter({ hasText: "Secure note" }).click();
  await page.getByLabel("Label").fill("Office safe");
  await page.getByLabel(/^Note$/).fill("Behind the painting, e2e_note_body.");

  await page.getByRole("button", { name: "Add custom field" }).click();
  await page.getByLabel("Custom field 1 name").fill("Combination");
  await page.getByLabel("Custom field 1 value").fill(COMBINATION);
  await page.getByRole("checkbox", { name: "Hidden" }).first().check();
  // Masked in the form too, value kept (newlines and all) until shown.
  await expect(page.getByLabel("Custom field 1 value (hidden)")).toBeVisible();
  await expect(page.getByText("e2e_combo_12-34-56")).toHaveCount(0);
  await page.getByRole("button", { name: "Show custom field 1" }).click();
  await expect(page.getByLabel("Custom field 1 value", { exact: true })).toHaveValue(COMBINATION);
  await page.getByRole("button", { name: "Hide custom field 1" }).click();
  await page.getByRole("button", { name: "Add custom field" }).click();
  await page.getByLabel("Custom field 2 name").fill("Floor");
  await page.getByLabel("Custom field 2 value").fill("B1");

  // A name the type already has is refused before it's sent.
  await page.getByRole("button", { name: "Add custom field" }).click();
  await page.getByLabel("Custom field 3 name").fill("note");
  await page.getByRole("button", { name: "Store secret" }).click();
  await expect(page.getByText("This type already has a field by that name")).toBeVisible();
  await page.getByRole("button", { name: "Remove custom field 3" }).click();

  await page.getByRole("button", { name: "Store secret" }).click();
  await page.waitForURL(/\/secrets\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { name: "Office safe" })).toBeVisible();
  await expect(page.getByText("e2e_combo_12-34-56")).toHaveCount(0);

  await page.getByRole("button", { name: "Reveal" }).click();
  await expect(page.getByText("Behind the painting, e2e_note_body.")).toBeVisible();
  await expect(page.getByText("B1", { exact: true })).toBeVisible();
  // The hidden one is masked even when the secret is open.
  await expect(page.getByText("e2e_combo_12-34-56")).toHaveCount(0);
  await page.getByRole("button", { name: "Show Combination" }).click();
  await expect(page.getByText("e2e_combo_12-34-56")).toBeVisible();

  // Edit: the custom fields come back; removing one makes a new version.
  await page.getByRole("link", { name: "Edit" }).click();
  await expect(page.getByLabel("Custom field 1 name")).toHaveValue("Combination");
  await expect(page.getByLabel("Custom field 2 name")).toHaveValue("Floor");
  await page.getByRole("button", { name: "Remove custom field 2" }).click();
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("New values saved as version 2.")).toBeVisible();
  await page.waitForURL(/\/secrets\/[0-9a-f-]{36}$/);
  await page.getByRole("button", { name: "Reveal" }).click();
  await expect(page.getByText("Behind the painting, e2e_note_body.")).toBeVisible();
  await expect(page.getByText("B1", { exact: true })).toHaveCount(0);

  // The hidden value, untouched through that edit, kept its second line.
  await page.getByRole("link", { name: "Edit" }).click();
  await page.getByRole("button", { name: "Show custom field 1" }).click();
  await expect(page.getByLabel("Custom field 1 value", { exact: true })).toHaveValue(COMBINATION);
});

test("the generator makes a passphrase from the wordlist", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  await signInForFeatureTest(page, email);

  await page.goto(`/vaults/${vaultId}`);
  await page.getByRole("link", { name: "New secret" }).first().click();
  await page.getByRole("listitem").filter({ hasText: "Password" }).first().click();

  const password = page.getByLabel(/^Password$/);
  await page.getByRole("button", { name: "Generate password" }).click();
  await expect(password).toHaveValue(/^.{24}$/); // the quick default, at once
  const panel = page.getByRole("group", { name: "Generate password" });
  await expect(panel).toBeVisible();

  await panel.getByRole("radio", { name: "Passphrase" }).click();
  // Six words by default (some list words have a hyphen of their own).
  await expect(password).toHaveValue(/^[a-z]+(-[a-z]+){5,}$/);
  await panel.getByLabel("Between words").selectOption(".");
  await panel.getByRole("checkbox", { name: "Capitalize words" }).check();
  await expect(password).toHaveValue(/^[A-Z][a-z-]*(\.[A-Z][a-z-]*){5}$/);
  await expect(panel.getByText(/≈ 77 bits/)).toBeVisible();

  await panel.getByRole("radio", { name: "Characters" }).click();
  await panel.getByRole("checkbox", { name: "!@#…" }).uncheck();
  await expect(password).toHaveValue(/^[A-Za-z2-9]{24}$/);
  await panel.getByRole("button", { name: "Done" }).click();
  await expect(panel).toHaveCount(0);
});
