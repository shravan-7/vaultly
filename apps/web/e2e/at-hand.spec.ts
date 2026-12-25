import { expect, test } from "@playwright/test";
import { registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

/** One-time codes, favorites and recently opened secrets (ADR-091). */

test("a secret gives one-time codes, and stays at hand on the dashboard", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "At hand");
  const vault = await seedVault(request, owner, ws, "Production");
  await signInForFeatureTest(page, owner);

  await page.goto(`/vaults/${vault}/secrets/new`);
  await page.getByRole("button", { name: /^Password/ }).click();
  await page.getByLabel("Label", { exact: true }).fill("Registrar");
  await page.getByLabel("Password", { exact: true }).fill("hG7#pQ2vLm9z");
  const key = page.getByRole("textbox", { name: /^One-time code key/ });
  await key.fill("123456");
  await page.getByRole("button", { name: "Store secret" }).click();
  await expect(page.getByText("This isn't a one-time code key")).toBeVisible();
  await key.fill("jbsw y3dp ehpk 3pxp");
  await page.getByRole("button", { name: "Store secret" }).click();
  await expect(page.getByRole("heading", { name: "Registrar", level: 1 })).toBeVisible();

  const favorite = page.getByRole("button", { name: "Favorite" });
  await favorite.click();
  await expect(favorite).toHaveAttribute("aria-pressed", "true");

  await page.getByRole("button", { name: "Reveal", exact: true }).click();
  await expect(page.getByText(/^\d{3} \d{3}$/)).toBeVisible();
  await expect(page.getByText("JBSWY3DPEHPK3PXP")).toBeHidden();

  // A phone fits the page, for all its buttons.
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth - window.innerWidth))
    .toBeLessThanOrEqual(0);
  await page.setViewportSize({ width: 1280, height: 720 });

  await page.goto("/dashboard");
  const favorites = page.getByRole("region", { name: "Favorites" });
  await expect(favorites.getByRole("link")).toHaveText(["Registrar"]);
  // A favorite isn't listed twice.
  await expect(page.getByRole("region", { name: "Recently opened" })).toHaveCount(0);
  await favorites.getByRole("link").click();
  await favorite.click();
  await expect(favorite).toHaveAttribute("aria-pressed", "false");
  await page.goto("/dashboard");
  await expect(page.getByRole("region", { name: "Recently opened" }).getByRole("link")).toHaveText([
    "Registrar",
  ]);
  await expect(favorites).toHaveCount(0);
});
