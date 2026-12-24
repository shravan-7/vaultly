import { expect, test, type Page } from "@playwright/test";
import { confirmItsYou, registerUser, signInForFeatureTest } from "./support";

/**
 * Slice 1.2 against the live API: a new user creates workspaces, switches
 * between them, renames one, and deletes one behind a typed confirmation.
 * Workspace-scoped requests carry the current workspace in X-Workspace-ID.
 */

async function createWorkspace(page: Page, name: string): Promise<void> {
  await page.getByRole("button", { name: "New workspace" }).first().click();
  const dialog = page.getByRole("dialog", { name: "New workspace" });
  await dialog.getByLabel("Name").fill(name);
  await dialog.getByRole("button", { name: "Create workspace" }).click();
  await expect(dialog).toBeHidden();
}

/** The explicitly chosen workspace, as persisted by lib/workspace/store.ts. */
async function chosenWorkspaceId(page: Page): Promise<string | null> {
  return page.evaluate(() => {
    const raw = window.localStorage.getItem("vaultly-workspace");
    return raw ? (JSON.parse(raw) as { state: { workspaceId: string } }).state.workspaceId : null;
  });
}

const row = (page: Page, name: string) =>
  page
    .getByRole("list", { name: "Workspaces", exact: true })
    .getByRole("listitem")
    .filter({ hasText: name });

test("workspace lifecycle: create, switch, rename, delete", async ({ page, request }) => {
  const email = await registerUser(request);
  await signInForFeatureTest(page, email);

  await page.goto("/workspaces");
  await expect(page.getByRole("heading", { name: "Create your first workspace" })).toBeVisible();

  // Create two; each new one becomes current.
  await createWorkspace(page, "Acme Corp");
  await expect(row(page, "Acme Corp")).toContainText("acme-corp");
  await expect(row(page, "Acme Corp")).toContainText("Current");
  await createWorkspace(page, "Globex");
  await expect(row(page, "Globex")).toContainText("Current");
  await expect(row(page, "Acme Corp")).not.toContainText("Current");

  // Counts are listed (nothing inside yet).
  await expect(row(page, "Acme Corp")).toContainText("Owner");
  await expect(row(page, "Acme Corp")).toContainText("1 person · 0 vaults · 0 secrets");

  // Duplicate names are refused for the same owner.
  await page.getByRole("button", { name: "New workspace" }).first().click();
  const dialog = page.getByRole("dialog", { name: "New workspace" });
  await dialog.getByLabel("Name").fill("acme corp");
  await dialog.getByRole("button", { name: "Create workspace" }).click();
  await expect(dialog.getByRole("alert")).toHaveText(
    "You already have a workspace with this name.",
  );
  await dialog.getByRole("button", { name: "Cancel" }).click();

  // Switching makes Acme current, and workspace-scoped requests follow it.
  await page.getByRole("button", { name: "Switch to Acme Corp" }).click();
  await expect(row(page, "Acme Corp")).toContainText("Current");
  const acmeId = await chosenWorkspaceId(page);
  expect(acmeId).toMatch(/^[0-9a-f-]{36}$/);
  const scoped = page.waitForRequest((req) => req.url().includes("/api/v1/access-requests"));
  await page.goto("/dashboard");
  expect((await scoped).headers()["x-workspace-id"]).toBe(acmeId);

  // Rename in settings; the address stays.
  await page.goto("/settings/workspace");
  const name = page.getByLabel("Name");
  await expect(name).toHaveValue("Acme Corp");
  await name.fill("Acme Renamed");
  await page.getByRole("button", { name: "Save name" }).click();
  await expect(page.getByText("Workspace renamed")).toBeVisible();
  // Slugs are global, so a parallel run may have taken acme-corp first.
  await expect(page.getByText(/^acme-corp(-[a-z0-9]{4})?$/)).toBeVisible();

  // Delete requires typing the name.
  await page.getByRole("button", { name: "Delete workspace" }).click();
  const confirm = page.getByRole("dialog", { name: "Delete Acme Renamed?" });
  const confirmButton = confirm.getByRole("button", { name: "Delete workspace" });
  await expect(confirmButton).toBeDisabled();
  await confirm.getByRole("textbox").fill("Acme Renamed");
  await confirmButton.click();

  // A sensitive action: confirm it's you first (Slice 4.4), then it goes on.
  const reverify = page.getByRole("dialog", { name: "Confirm it's you" });
  await expect(reverify).toBeVisible();
  // With two-factor on, it takes a code (Slice 4.5 made it mandatory here).
  await reverify.getByLabel("Code").fill("000000");
  await reverify.getByRole("button", { name: "Confirm" }).click();
  await expect(reverify.getByRole("alert")).toContainText("That code isn't right");
  await confirmItsYou(page, email);

  await page.waitForURL("**/workspaces");
  await expect(row(page, "Acme Renamed")).toHaveCount(0);
  await expect(row(page, "Globex")).toContainText("Current");

  // It waits below, and its owner can bring it back (ADR-085).
  const deleted = page.getByRole("list", { name: "Deleted workspaces" });
  await expect(deleted).toContainText("gone for good in 30 days");
  await deleted.getByRole("button", { name: "Restore Acme Renamed" }).click();
  await expect(row(page, "Acme Renamed")).toHaveCount(1);
  await expect(deleted).toBeHidden();
});
