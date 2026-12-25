import { expect, test } from "@playwright/test";
import { registerUser, seedWorkspace, signInForFeatureTest } from "./support";

/**
 * Slice 1.3 against the live API: vault CRUD inside the current workspace,
 * scoped by X-Workspace-ID, with no leakage into another workspace.
 */
test("vault lifecycle inside a workspace", async ({ page, request }) => {
  const email = await registerUser(request);
  const acmeId = await seedWorkspace(request, email, "Acme");
  await signInForFeatureTest(page, email);
  const main = page.getByRole("main");

  await page.goto("/vaults");
  await expect(page.getByRole("heading", { name: "No vaults yet" })).toBeVisible();

  // Create: the request names the current workspace, and lands on the vault.
  await page.getByRole("button", { name: "New vault" }).first().click();
  const dialog = page.getByRole("dialog", { name: "New vault" });
  await dialog.getByLabel("Name").fill("Production");
  await dialog.getByLabel(/Description/).fill("Payments stack");
  await dialog.getByRole("radio", { name: "Steel" }).click();
  const created = page.waitForRequest(
    (req) => req.method() === "POST" && req.url().endsWith("/api/v1/vaults"),
  );
  await dialog.getByRole("button", { name: "Create vault" }).click();
  expect((await created).headers()["x-workspace-id"]).toBe(acmeId);

  await page.waitForURL(/\/vaults\/[0-9a-f-]{36}$/);
  await expect(page.getByRole("heading", { name: "Production" })).toBeVisible();
  await expect(page.getByText("Payments stack")).toBeVisible();
  await expect(page.getByRole("heading", { name: "No secrets yet" })).toBeVisible();

  // Edit name, description and color.
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("menuitem", { name: "Edit vault" }).click();
  const edit = page.getByRole("dialog", { name: "Edit vault" });
  await edit.getByLabel("Name").fill("Prod");
  await edit.getByLabel(/Description/).fill("All production creds");
  await edit.getByRole("radio", { name: "Umber" }).click();
  await edit.getByRole("button", { name: "Save changes" }).click();
  await expect(edit).toBeHidden();
  await expect(page.getByRole("heading", { name: "Prod" })).toBeVisible();
  await expect(page.getByText("All production creds")).toBeVisible();

  // The list shows it with its secret count; a second vault, then search.
  await page.getByRole("link", { name: "Vaults" }).first().click();
  await page.waitForURL(/\/vaults$/);
  await expect(main.getByRole("listitem").filter({ hasText: "Prod" })).toContainText("0 secrets");
  await page.getByRole("button", { name: "New vault" }).click();
  await page.getByRole("dialog", { name: "New vault" }).getByLabel("Name").fill("Staging");
  await page.getByRole("button", { name: "Create vault" }).click();
  await page.waitForURL(/\/vaults\/[0-9a-f-]{36}$/);
  await page.goto("/vaults");
  await expect(main.getByRole("listitem")).toHaveCount(2);
  await page.getByRole("searchbox", { name: "Search vaults" }).fill("stag");
  await expect(main.getByRole("listitem")).toHaveCount(1);
  await expect(main.getByRole("listitem")).toContainText("Staging");
  await page.getByRole("searchbox", { name: "Search vaults" }).fill("");

  // Another workspace sees none of them.
  await page.goto("/workspaces");
  await page.getByRole("button", { name: "New workspace" }).first().click();
  await page.getByRole("dialog", { name: "New workspace" }).getByLabel("Name").fill("Other");
  await page.getByRole("button", { name: "Create workspace" }).click();
  const workspaces = page
    .getByRole("list", { name: "Workspaces", exact: true })
    .getByRole("listitem");
  await expect(workspaces.filter({ hasText: "Other" })).toContainText("Current");
  await expect(workspaces.filter({ hasText: "Acme" })).toContainText("2 vaults");
  await page.goto("/vaults");
  await expect(page.getByRole("heading", { name: "No vaults yet" })).toBeVisible();

  // Back in Acme: delete Prod behind the typed confirmation.
  await page.goto("/workspaces");
  await page.getByRole("button", { name: "Switch to Acme" }).click();
  await page.goto("/vaults");
  await main.getByRole("link", { name: /Prod/ }).click();
  await page.getByRole("button", { name: "More" }).click();
  await page.getByRole("menuitem", { name: "Delete vault" }).click();
  const confirm = page.getByRole("dialog", { name: "Delete Prod?" });
  await confirm.getByRole("textbox").fill("Prod");
  await confirm.getByRole("button", { name: "Delete vault" }).click();
  await page.waitForURL(/\/vaults$/);
  await expect(main.getByRole("listitem")).toHaveCount(1);
  await expect(main.getByRole("listitem")).toContainText("Staging");
});
