import { expect, test } from "@playwright/test";
import { registerUser, seedVault, seedWorkspace, signInForFeatureTest } from "./support";

test("a new workspace's dashboard says what's left to set up, until it's put away", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Brand new");
  await signInForFeatureTest(page, owner);
  await page.goto("/dashboard");
  const steps = page.getByRole("region", { name: "First steps" });
  await expect(steps.getByRole("link")).toHaveText([
    "Make a vault",
    "Store a secret",
    "Invite someone",
  ]);

  await seedVault(request, owner, ws, "Production");
  await page.reload();
  await expect(steps.getByText("Make a vault (done)")).toBeVisible();
  await expect(steps.getByRole("link")).toHaveText(["Store a secret", "Invite someone"]);
  await steps.getByRole("link", { name: "Invite someone" }).click();
  await expect(page.getByRole("heading", { name: "Members of Brand new" })).toBeVisible();

  await page.goto("/dashboard");
  await steps.getByRole("button", { name: "Hide" }).click();
  await expect(steps).toBeHidden();
  await page.reload();
  await expect(page.getByRole("list", { name: "Counts" })).toBeVisible();
  await expect(steps).toBeHidden();
});
