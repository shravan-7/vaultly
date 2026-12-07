import { expect, test } from "@playwright/test";
import { linkTo, readEmail, registerUnverifiedUser, signInForFeatureTest } from "./support";

/**
 * Slices 2.1 and 4.1 against the live stack: registering sends a real email
 * through the worker to Mailpit. Until its link is followed, the app shows
 * the verification wall instead of workspaces (account settings stay open,
 * under a banner). Verifying in another tab lifts the wall by itself.
 */

test("sign up, see the wall, verify from the email, and land in the app", async ({
  page,
  context,
  request,
}) => {
  const email = await registerUnverifiedUser(request);
  await signInForFeatureTest(page, email);

  const wall = page.getByRole("region", { name: "Check your inbox" });
  await expect(wall).toBeVisible();
  await expect(wall).toContainText(email);
  await expect(wall.getByRole("button", { name: /Resend/ })).toBeVisible();

  const banner = page.getByRole("region", { name: "Verify your email" });
  await wall.getByRole("link", { name: "Account settings" }).click();
  await expect(banner).toBeVisible();
  await expect(banner).toContainText(email);
  await page.goto("/dashboard");
  await expect(wall).toBeVisible();

  // The email the worker delivered, with the token in the link's fragment.
  const text = await readEmail(request, email, "Verify your email");
  const link = linkTo(text, "/verify-email#token=");

  // Followed in another tab, as from a mail app: the wall lifts here too.
  const other = await context.newPage();
  await other.goto(link);
  await expect(other.getByRole("heading", { name: "Email verified" })).toBeVisible();
  // The token is dropped from the address bar once read.
  expect(new URL(other.url()).hash).toBe("");
  await expect(wall).toBeHidden({ timeout: 20_000 });
  await other.close();

  await page.goto("/settings/profile");
  await expect(banner).toBeHidden();
  await expect(page.getByText("Verified", { exact: true })).toBeVisible();

  // The link is single-use.
  await page.goto(link);
  await expect(page.getByRole("heading", { name: "This link doesn't work" })).toBeVisible();
});

test("a bad link offers a new one, paced to one a minute", async ({ page, request }) => {
  const email = await registerUnverifiedUser(request);
  await signInForFeatureTest(page, email);

  await page.goto("/verify-email#token=not-a-real-token");
  await expect(page.getByRole("heading", { name: "This link doesn't work" })).toBeVisible();

  // Registration's email went out moments ago, so the API asks us to wait
  // and the button counts down instead of failing.
  await page.getByRole("button", { name: "Resend email" }).click();
  await expect(page.getByRole("button", { name: /Resend in \d+s/ })).toBeDisabled();

  await page.goto("/settings/profile");
  await expect(page.getByText("Not verified", { exact: true })).toBeVisible();
});
