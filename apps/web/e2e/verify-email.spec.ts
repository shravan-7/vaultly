import { expect, test } from "@playwright/test";
import { linkTo, readEmail, registerUser, signInForFeatureTest } from "./support";

/**
 * Slice 2.1 against the live stack: registering sends a real email through
 * the worker to Mailpit; its link verifies the address, and the app's
 * "verify your email" prompt goes away.
 */

test("sign up, follow the emailed link, and the verify prompt goes away", async ({
  page,
  request,
}) => {
  const email = await registerUser(request);
  await signInForFeatureTest(page, email);

  const banner = page.getByRole("region", { name: "Verify your email" });
  await expect(banner).toBeVisible();
  await expect(banner).toContainText(email);

  // The email the worker delivered, with the token in the link's fragment.
  const text = await readEmail(request, email, "Verify your email");
  const link = linkTo(text, "/verify-email#token=");

  await page.goto(link);
  await expect(page.getByRole("heading", { name: "Email verified" })).toBeVisible();
  // The token is dropped from the address bar once read.
  expect(new URL(page.url()).hash).toBe("");

  await page.getByRole("link", { name: "Continue to Vaultly" }).click();
  await page.waitForURL("**/dashboard");
  await expect(banner).toBeHidden();

  await page.goto("/settings/profile");
  await expect(page.getByText("Verified", { exact: true })).toBeVisible();

  // The link is single-use.
  await page.goto(link);
  await expect(page.getByRole("heading", { name: "This link doesn't work" })).toBeVisible();
});

test("a bad link offers a new one, paced to one a minute", async ({ page, request }) => {
  const email = await registerUser(request);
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
