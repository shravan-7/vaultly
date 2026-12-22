import { createHmac } from "node:crypto";
import { createServer, type IncomingHttpHeaders } from "node:http";
import type { AddressInfo } from "node:net";
import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  confirmItsYou,
  registerUser,
  seedVault,
  seedWorkspace,
  signInForFeatureTest,
} from "./support";

interface Received {
  headers: IncomingHttpHeaders;
  body: string;
}

/** A receiver on the loopback, which the E2E worker is allowed to reach. */
async function receiver() {
  const got: Received[] = [];
  let status = 200;
  const server = createServer((req, res) => {
    let body = "";
    req.on("data", (chunk: Buffer) => (body += chunk.toString()));
    req.on("end", () => {
      got.push({ headers: req.headers, body });
      res.writeHead(status).end("noted by the receiver");
    });
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  return {
    got,
    url: `http://127.0.0.1:${(server.address() as AddressInfo).port}/hook`,
    answer: (next: number) => (status = next),
    close: () => new Promise((resolve) => server.close(resolve)),
  };
}

/**
 * Slice 10.2 against the live stack: an owner adds a webhook, a test and a
 * real event arrive signed with the secret shown once, and one the receiver
 * says is gone turns it off and shows under the bell.
 */
test("an owner adds a webhook, gets signed events, and hears when it's turned off", async ({
  page,
  request,
}) => {
  const hook = await receiver();
  try {
    const owner = await registerUser(request);
    const ws = await seedWorkspace(request, owner, "Hooks Co");
    const vault = await seedVault(request, owner, ws, "Deploy");
    await signInForFeatureTest(page, owner);
    await page.goto("/settings/profile");
    await page.getByRole("link", { name: "Webhooks" }).click();
    await expect(page.getByText("No webhooks")).toBeVisible();

    await page.getByRole("button", { name: "New webhook" }).click();
    const form = page.getByRole("dialog");
    await form.getByRole("button", { name: "Create webhook" }).click();
    await expect(form.getByText("Choose at least one event")).toBeVisible();
    await form.getByLabel("Name", { exact: true }).fill("Deploy bot");
    await form.getByLabel("URL", { exact: true }).fill(hook.url);
    await form.getByLabel("Vault updated").check();
    await form.getByRole("button", { name: "Create webhook" }).click();
    await confirmItsYou(page, owner);
    const shown = page.getByRole("dialog", { name: "Webhook created" });
    const secret = (await shown.getByLabel("Signing secret", { exact: true }).textContent()) ?? "";
    expect(secret).toMatch(/^whsec_/);
    await shown.getByRole("button", { name: "Done" }).click();
    await expect(page.getByRole("heading", { name: "Deploy bot" })).toBeVisible();
    await expect(page.getByText(secret)).toHaveCount(0);

    const deliveries = page.getByRole("region", { name: "Deliveries" });
    await page.getByRole("button", { name: "Send a test" }).click();
    await expect(deliveries.getByRole("listitem").filter({ hasText: "Test" })).toContainText(
      "Delivered",
      { timeout: 15_000 },
    );

    const rename = async (name: string) => {
      const res = await request.patch(`${API_BASE}/vaults/${vault}`, {
        data: { name },
        headers: {
          Authorization: `Bearer ${await apiToken(request, owner)}`,
          "X-Workspace-ID": ws,
        },
      });
      expect(res.status(), await res.text()).toBe(200);
    };
    await rename("Deploys");
    await page.reload();
    const event = deliveries.getByRole("listitem").filter({ hasText: "Vault updated" });
    await expect(event).toContainText("Delivered", { timeout: 15_000 });
    await event.getByText("Response").click();
    await expect(event.getByText("noted by the receiver")).toBeVisible();

    const { headers, body } = hook.got.at(-1) as Received;
    expect(JSON.parse(body)).toMatchObject({
      type: "vault.updated",
      data: { workspace: { name: "Hooks Co" }, actor: { email: owner }, resource: { id: vault } },
    });
    const signed = `${headers["webhook-id"]}.${headers["webhook-timestamp"]}.${body}`;
    const key = Buffer.from(secret.replace("whsec_", ""), "base64");
    expect(headers["webhook-signature"]).toBe(
      `v1,${createHmac("sha256", key).update(signed).digest("base64")}`,
    );

    // Gone: turned off at once, and the owner is told.
    hook.answer(410);
    await rename("Deployments");
    await page.reload();
    await expect(page.getByText("Turned off: failing")).toBeVisible({ timeout: 15_000 });
    await page.reload();
    await page.getByRole("button", { name: /^Notifications/ }).click();
    await expect(page.getByText("The webhook Deploy bot was turned off")).toBeVisible();
    await page.keyboard.press("Escape");

    hook.answer(200);
    await page.getByRole("button", { name: "Turn on" }).click();
    await expect(page.getByText("Webhook on")).toBeVisible();
    await page.getByRole("button", { name: "Delete" }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Delete" }).click();
    await expect(page.getByText("No webhooks")).toBeVisible();
  } finally {
    await hook.close();
  }
});
