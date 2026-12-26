import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  execE2eSql,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/** Rotation reminders and health (ADR-089). */

test("a secret says when it's due to change; Health lists what's worth changing", async ({
  page,
  request,
}) => {
  const owner = await registerUser(request);
  const ws = await seedWorkspace(request, owner, "Healthy");
  const vault = await seedVault(request, owner, ws, "Production");
  const seed = async (label: string, password: string) => {
    const res = await request.post(`${API_BASE}/vaults/${vault}/secrets`, {
      data: { type: "password", label, fields: { password } },
      headers: { Authorization: `Bearer ${await apiToken(request, owner)}`, "X-Workspace-ID": ws },
    });
    expect(res.status(), await res.text()).toBe(201);
    return ((await res.json()) as { data: { id: string } }).data.id;
  };
  const mail = await seed("Mail relay", "hG7#pQ2vLm9z");
  await seed("Backup relay", "hG7#pQ2vLm9z");
  await seed("Old router", "Password2026!");
  await seed("Fine", "kT4!wZ8rNq6y");
  await signInForFeatureTest(page, owner);

  await page.goto(`/vaults/${vault}/secrets/${mail}/edit`);
  await page.getByLabel("Change every").selectOption("90 days");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("change by")).toBeVisible();
  execE2eSql(`UPDATE secrets SET rotated_at = now() - interval '100 days' WHERE id = '${mail}'`);
  // The app didn't make that change, so it may go on showing what it loaded before.
  await page.reload();

  await page.getByRole("link", { name: /^Review/ }).click();
  await page.getByRole("link", { name: "Health" }).click();
  const list = page.getByRole("list", { name: "Secrets worth changing" });
  await expect(page.getByText(/4 secrets checked/)).toBeVisible();
  await expect(list).toContainText("Was due to change 10 days ago");
  await expect(list).toContainText("Same value as Backup relay");
  await expect(list).not.toContainText("Fine");
  const weak = page.getByRole("button", { name: "1 Weak" });
  await weak.click();
  await expect(list.getByRole("listitem").filter({ has: page.getByRole("link") })).toHaveCount(1);
  await expect(list.getByRole("link", { name: "Old router", exact: true })).toBeVisible();
  await expect(list.getByRole("link", { name: "Change it: Old router" })).toHaveAttribute(
    "href",
    /\/edit$/,
  );
  await weak.click();

  // A new value settles it.
  await list.getByRole("link", { name: "Mail relay", exact: true }).click();
  await expect(page.getByText("Due to change on")).toBeVisible();
  await page.getByRole("link", { name: "Change it" }).click();
  await page.getByLabel("Password", { exact: true }).fill("bN5$xJ3cVg8t");
  await page.getByRole("button", { name: "Save changes" }).click();
  await expect(page.getByText("change by")).toBeVisible();
  await page.goto("/secret-health");
  await expect(list.getByRole("link", { name: "Old router", exact: true })).toBeVisible();
  await expect(list).not.toContainText("Mail relay");
});
