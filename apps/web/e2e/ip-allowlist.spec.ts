import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import { confirmItsYou, registerUser, seedWorkspace, signInForFeatureTest } from "./support";

/**
 * Slice 12.3 against the live API: the owner limits a workspace to their own
 * address; from another one, the app says why it's closed.
 */
test("a workspace limited to an address is closed from another", async ({ page, request }) => {
  const email = await registerUser(request);
  await seedWorkspace(request, email, "Acme Corp");

  // The API trusts loopback to say where a client is (ADR-020).
  let ip = "203.0.113.7";
  await page.route(`${API_BASE}/**`, (route) =>
    route.continue({ headers: { ...route.request().headers(), "x-forwarded-for": ip } }),
  );
  await signInForFeatureTest(page, email);
  await page.goto("/settings/workspace");
  const section = page.getByRole("region", { name: "IP allowlist" });
  await expect(section).toContainText("connecting from 203.0.113.7");

  // A list without your own address is refused.
  await section.getByLabel("People").fill("198.51.100.0/24");
  await section.getByRole("button", { name: "Save allowlist" }).click();
  await confirmItsYou(page, email);
  await expect(section.getByRole("alert")).toContainText("lock you out");

  await section.getByRole("button", { name: "Add my address" }).click();
  await section.getByRole("button", { name: "Save allowlist" }).click();
  await expect(section.getByLabel("People")).toHaveValue("198.51.100.0/24\n203.0.113.7/32");
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/ip-settings.png` });

  ip = "192.0.2.50";
  await page.goto("/vaults");
  await expect(
    page.getByRole("heading", { name: "Not available from this network" }),
  ).toBeVisible();
  if (process.env.SHOTS) await page.screenshot({ path: `${process.env.SHOTS}/ip-gate.png` });

  // Back on the network. The app also asks again by itself (when live updates
  // reconnect), and may open the page before the button is pressed.
  const tryAgain = page.getByRole("button", { name: "Try again" });
  await expect(tryAgain).toBeEnabled();
  ip = "198.51.100.20";
  await tryAgain.click({ timeout: 5_000 }).catch(async (err: unknown) => {
    if (await tryAgain.isVisible()) throw err;
  });
  await expect(page.getByRole("heading", { name: "Vaults", exact: true })).toBeVisible();
});
