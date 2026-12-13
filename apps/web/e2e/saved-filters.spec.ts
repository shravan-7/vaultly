/* eslint-disable no-console */
import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
  toggleFilter,
} from "./support";

/**
 * Slice 5.5 against the live API: build a filter, save it, clear it, and
 * re-apply it from the Saved menu; then rename and delete it.
 */
test("save a filter, clear it, re-apply it, rename and delete it", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vault = await seedVault(request, email, ws, "Production");
  const headers = {
    Authorization: `Bearer ${await apiToken(request, email)}`,
    "X-Workspace-ID": ws,
  };
  for (const [label, environmentTag, tags] of [
    ["Billing prod", "production", ["billing"]],
    ["Billing staging", "staging", ["billing"]],
    ["Orders prod", "production", ["orders"]],
  ] as const) {
    const res = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
      headers,
      data: {
        type: "password",
        label,
        environmentTag,
        tags,
        fields: { password: "pw-12345678" },
      },
    });
    expect(res.status(), await res.text()).toBe(201);
  }

  await signInForFeatureTest(page, email);
  await page.goto(`/vaults/${vault}`);
  const rows = page.getByRole("region", { name: "Secrets" }).getByRole("listitem");
  await expect(rows).toHaveCount(3);
  // No saved filters yet: no menu.
  await expect(page.getByRole("button", { name: /^Saved/ })).toHaveCount(0);

  // Build a filter and save it.
  await toggleFilter(page, "Production");
  await page.getByRole("button", { name: "#billing", exact: true }).click();
  await expect(rows).toHaveCount(1);
  await page.getByRole("button", { name: "Save filter" }).click();
  const save = page.getByRole("dialog", { name: "Save this filter" });
  await save.getByLabel("Name").fill("Prod billing");
  await save.getByRole("button", { name: "Save filter" }).click();
  await expect(save).toBeHidden();

  // Clear it, then bring it back from the menu.
  await page.getByRole("button", { name: "Clear all" }).click();
  await expect(rows).toHaveCount(3);
  page.on("pageerror", (e) => console.log("PAGEERROR", e.message));
  page.on("console", (m) => console.log("CONSOLE", m.type(), m.text()));
  await page.getByRole("button", { name: /^Saved/ }).click();
  await page
    .getByRole("list", { name: "Saved filters" })
    .getByRole("button", { name: "Prod billing", exact: true })
    .click();
  console.log("URL after apply", page.url());
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText("Billing prod");
  await expect(page).toHaveURL(/environment=production/);

  // Names are unique per vault.
  await page.getByRole("button", { name: "Save filter" }).click();
  const again = page.getByRole("dialog", { name: "Save this filter" });
  await again.getByLabel("Name").fill("Prod billing");
  await again.getByRole("button", { name: "Save filter" }).click();
  await expect(again.getByRole("alert")).toBeVisible();
  await again.getByRole("button", { name: "Cancel" }).click();

  // Rename it, then delete it.
  await page.getByRole("button", { name: /^Saved/ }).click();
  await page.getByRole("button", { name: "Rename Prod billing" }).click();
  const rename = page.getByRole("dialog", { name: "Rename saved filter" });
  await rename.getByLabel("Name").fill("Billing, production");
  await rename.getByRole("button", { name: "Rename" }).click();
  await expect(rename).toBeHidden();
  await expect(
    page
      .getByRole("list", { name: "Saved filters" })
      .getByRole("button", { name: "Billing, production", exact: true }),
  ).toBeVisible();

  await page.getByRole("button", { name: "Delete Billing, production" }).click();
  await page
    .getByRole("dialog", { name: /Delete/ })
    .getByRole("button", { name: "Delete filter" })
    .click();
  await expect(page.getByRole("button", { name: /^Saved/ })).toHaveCount(0);

  // It survives a reload only while it exists.
  await page.reload();
  await expect(page.getByRole("button", { name: /^Saved/ })).toHaveCount(0);
});
