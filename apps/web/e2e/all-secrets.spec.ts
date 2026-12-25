import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import { apiToken, registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

test("the Secrets page lists every vault's secrets, and narrows to one vault or to favorites", async ({
  page,
  request,
}) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const production = await seedVault(request, email, ws, "Production");
  const tooling = await seedVault(request, email, ws, "Tooling");
  const headers = {
    Authorization: `Bearer ${await apiToken(request, email)}`,
    "X-Workspace-ID": ws,
  };
  for (const [vault, label] of [
    [production, "Billing"],
    [production, "Orders"],
    [tooling, "Grafana"],
  ] as const) {
    const res = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
      headers,
      data: { type: "password", label, fields: { password: "pw-12345678" } },
    });
    expect(res.status(), await res.text()).toBe(201);
  }

  await signInForFeatureTest(page, email);
  await page.goto("/secrets");
  await expect(page.getByRole("heading", { level: 1, name: "All secrets" })).toBeVisible();
  const rows = page.getByRole("region", { name: "Secrets" }).getByRole("listitem");
  await expect(rows).toHaveCount(3);
  await expect(rows.filter({ hasText: "Grafana" })).toContainText("Password in Tooling");
  await expect(page.getByRole("link", { name: "All secrets", exact: true })).toHaveAttribute(
    "aria-current",
    "page",
  );

  // One vault, kept in the address.
  await page.getByRole("combobox", { name: "Vault" }).selectOption({ label: "Production" });
  await expect(rows).toHaveCount(2);
  await expect(page).toHaveURL(new RegExp(`vault=${production}`));
  await page.reload();
  await expect(rows).toHaveCount(2);
  await page.getByRole("combobox", { name: "Vault" }).selectOption({ label: "All vaults" });
  await expect(rows).toHaveCount(3);

  // The star is on the row; opening the secret isn't needed.
  await page.getByRole("button", { name: "Favorite: Grafana" }).click();
  await expect(page.getByRole("button", { name: "Favorite: Grafana" })).toHaveAttribute(
    "aria-pressed",
    "true",
  );
  await page.getByRole("button", { name: "Favorites", exact: true }).click();
  await expect(rows).toHaveCount(1);
  await expect(rows).toContainText("Grafana");

  // A new secret's vault is chosen in its form.
  await page.getByRole("link", { name: "New secret" }).click();
  await page.waitForURL("**/secrets/new");
  await page.getByRole("listitem").filter({ hasText: "API key" }).first().click();
  await page.getByLabel("Label").fill("Sentry");
  await page.getByLabel("Key", { exact: true }).fill("sk-1");
  await page.getByRole("button", { name: "Store secret" }).click();
  await expect(page.getByRole("combobox", { name: "Vault" })).toHaveAccessibleDescription(
    "Choose a vault",
  );
  await page.getByRole("combobox", { name: "Vault" }).selectOption({ label: "Tooling" });
  await page.getByRole("button", { name: "Store secret" }).click();
  await expect(page).toHaveURL(new RegExp(`/vaults/${tooling}/secrets/[0-9a-f-]{36}$`));
});
