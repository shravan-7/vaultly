import { expect, test } from "@playwright/test";
import { registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

/** Asking someone without an account for a secret (ADR-092). */

test("a link brings a secret into the vault, once", async ({ page, request, browser }) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Askers");
  const vault = await seedVault(request, owner, ws, "Production");
  await signInForFeatureTest(page, owner);

  await page.goto(`/vaults/${vault}`);
  const ask = async (label: string) => {
    await page.getByRole("button", { name: "More", exact: true }).click();
    await page.getByRole("menuitem", { name: "Ask for a secret" }).click();
    const dialog = page.getByRole("dialog", { name: "Ask for a secret" });
    await dialog.getByLabel("What do you need?").fill(label);
    await dialog.getByLabel("Type").selectOption("api_key");
    await dialog.getByLabel(/^Message/).fill("The live one, please");
    await dialog.getByRole("button", { name: "Make link" }).click();
    const ready = page.getByRole("dialog", { name: "Link ready" });
    const url = (await ready.getByLabel("Link", { exact: true }).textContent()) ?? "";
    expect(url).toContain("/send#");
    await ready.getByRole("button", { name: "Done" }).click();
    return url;
  };
  const url = await ask("Stripe key");
  const withdrawn = await ask("Not needed");

  await page.goto("/share-links");
  const waiting = page.getByRole("list", { name: "Asked for" });
  await expect(waiting.getByRole("listitem")).toHaveCount(2);
  await page.getByRole("button", { name: "Withdraw the request for Not needed" }).click();
  await page.getByRole("button", { name: "Withdraw", exact: true }).click();
  await expect(waiting.getByRole("listitem")).toHaveCount(1);

  // Someone else, signed in to nothing.
  const outside = await browser.newContext();
  const visitor = await outside.newPage();
  await visitor.goto(withdrawn);
  await expect(
    visitor.getByRole("heading", { name: "This link doesn't work any more" }),
  ).toBeVisible();
  await visitor.goto(url);
  await expect(visitor.getByRole("heading", { name: "Stripe key" })).toBeVisible();
  await expect(visitor.getByText("The live one, please")).toBeVisible();
  await visitor.getByRole("button", { name: "Send" }).click();
  await expect(visitor.getByText("Key is required")).toBeVisible();
  await visitor.getByLabel("Key", { exact: true }).fill("sk_live_123");
  await visitor.getByRole("button", { name: "Send" }).click();
  await expect(visitor.getByRole("heading", { name: "Sent" })).toBeVisible();
  await visitor.reload();
  await expect(
    visitor.getByRole("heading", { name: "This link doesn't work any more" }),
  ).toBeVisible();
  await outside.close();

  await expect(waiting).toBeHidden();
  await page.getByRole("button", { name: /^Notifications, 1 unread/ }).click();
  await page
    .getByRole("button", { name: /The secret you asked for is here/ })
    .first()
    .click();
  await expect(page.getByRole("heading", { name: "Stripe key", level: 1 })).toBeVisible();
});
