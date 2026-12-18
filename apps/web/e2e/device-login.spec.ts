import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import { PASSWORD, registerUser, skewClientClockBehind } from "./support";

const CLI = { "User-Agent": "vaultly-cli/0.0.0-e2e (Linux; amd64)" };

/**
 * Slice 8.2 against the live stack: `vaultly login` starts a device login
 * and opens the link; a signed-out person signs in, lands back on the
 * code, confirms it's them and approves; the CLI's next poll gets a
 * session.
 */
test("a person approves the CLI's sign-in from the link it opens", async ({ page, request }) => {
  const email = await registerUser(request, { twoFactor: false });

  // What the CLI does first.
  const started = await request.post(`${API_BASE}/auth/device`, { headers: CLI });
  expect(started.status(), await started.text()).toBe(200);
  const { deviceCode, userCode, verificationUriComplete } = (
    (await started.json()) as {
      data: { deviceCode: string; userCode: string; verificationUriComplete: string };
    }
  ).data;
  const poll = () =>
    request.post(`${API_BASE}/auth/device/token`, { data: { deviceCode }, headers: CLI });
  expect(await (await poll()).text()).toContain("authorization_pending");

  // Signed out, the link goes through sign-in and back to the code.
  await skewClientClockBehind(page);
  await page.goto(
    new URL(verificationUriComplete).pathname + new URL(verificationUriComplete).search,
  );
  await expect(page).toHaveURL(/\/signin\?next=/);
  await page.locator("#email").fill(email);
  await page.locator("#password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.waitForURL("**/device?code=*");

  const request_ = page.getByRole("region", { name: "Vaultly CLI on Linux" });
  await expect(request_).toContainText(userCode);
  await request_.getByRole("button", { name: "Approve" }).click();
  const confirm = page.getByRole("dialog", { name: "Confirm it's you" });
  await confirm.getByLabel("Your password").fill(PASSWORD);
  await confirm.getByRole("button", { name: "Confirm" }).click();
  await expect(page.getByText("The CLI is signed in")).toBeVisible();

  // The CLI's next poll, after its interval, is signed in.
  await page.waitForTimeout(5_200);
  const done = await poll();
  expect(done.status(), await done.text()).toBe(200);
  const session = ((await done.json()) as { data: { accessToken: string; refreshToken: string } })
    .data;
  const me = await request.get(`${API_BASE}/users/me`, {
    headers: { Authorization: `Bearer ${session.accessToken}` },
  });
  expect(me.status()).toBe(200);
  expect(await me.text()).toContain(email);

  // It's listed among the person's sessions.
  await page.goto("/settings/security");
  await expect(page.getByText("Vaultly CLI on Linux")).toBeVisible();
});
