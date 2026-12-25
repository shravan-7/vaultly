import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  confirmItsYou,
  linkTo,
  readEmail,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

/** Whether 7-Zip is installed, to open the downloaded archive. */
function has7z(): boolean {
  try {
    execFileSync("7z", ["i"], { stdio: "ignore" });
    return true;
  } catch {
    return false;
  }
}

/**
 * Slice 6.6 against the live API and worker: export a vault as an
 * encrypted ZIP from the vault page (after confirming it's you); the worker
 * emails a link to the app and, separately, the password; the link's page
 * downloads the archive, which opens with that password.
 */
test("export a vault as an encrypted ZIP", async ({ page, request }) => {
  const email = await registerUser(request);
  const ws = await seedWorkspace(request, email, "Acme");
  const vaultId = await seedVault(request, email, ws, "Production");
  const token = await apiToken(request, email);
  for (const data of [
    { type: "api_key", label: "Stripe key", fields: { key: "sk_export_e2e" } },
    { type: "password", label: "Admin", fields: { password: "pw_export_e2e" } },
  ]) {
    const res = await request.post(`${API_BASE}/vaults/${vaultId}/secrets`, {
      headers: { Authorization: `Bearer ${token}`, "X-Workspace-ID": ws },
      data,
    });
    expect(res.status()).toBe(201);
  }

  await signInForFeatureTest(page, email);
  await page.goto(`/vaults/${vaultId}`);
  await page.getByRole("button", { name: "More", exact: true }).click();
  await page.getByRole("menuitem", { name: "Export" }).click();
  const dialog = page.getByRole("dialog", { name: "Export Production" });
  await expect(dialog.getByRole("radio", { name: /Encrypted ZIP/ })).toBeChecked();
  await dialog.getByRole("button", { name: "Start export" }).click();
  await confirmItsYou(page, email);
  await expect(page.getByText("Export started")).toBeVisible();

  const ready = await readEmail(request, email, "Your Vaultly export is ready");
  const link = linkTo(ready, `/vaults/${vaultId}/exports/`);
  expect(ready).not.toContain("sk_export_e2e");
  const passwordMail = await readEmail(request, email, "The password for your Vaultly export");
  const password = passwordMail.match(/([a-km-zA-HJ-NP-Z2-9]{5}-){5}[a-km-zA-HJ-NP-Z2-9]{5}/)?.[0];
  expect(password, passwordMail).toBeDefined();
  expect(ready).not.toContain(password ?? "");

  // The dialog's list shows it ready.
  await expect(dialog.getByRole("button", { name: "Download" })).toBeVisible({ timeout: 15_000 });

  await page.goto(link);
  await expect(page.getByText("Its password is in a separate email.")).toBeVisible();
  const downloading = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download" }).click();
  const download = await downloading;
  expect(download.suggestedFilename()).toMatch(/^vaultly-production-\d{4}-\d{2}-\d{2}\.zip$/);
  const path = (await download.path()) ?? "";
  const bytes = readFileSync(path);
  expect(bytes.subarray(0, 2).toString()).toBe("PK");
  expect(bytes.toString("latin1")).not.toContain("sk_export_e2e");

  if (has7z()) {
    const out = mkdtempSync(join(tmpdir(), "vaultly-export-"));
    execFileSync("7z", ["x", "-y", `-p${password}`, `-o${out}`, path], { stdio: "ignore" });
    const json = readFileSync(join(out, "secrets.json"), "utf8");
    expect(json).toContain("sk_export_e2e");
    expect(json).toContain("pw_export_e2e");
  }

  // Audited.
  await page.goto("/audit-log");
  await expect(page.getByRole("region", { name: "Audit log entries" })).toContainText(
    "exported the vault",
  );
});
