import { createHmac } from "node:crypto";
import { createServer, type IncomingHttpHeaders } from "node:http";
import type { AddressInfo } from "node:net";
import { expect, test } from "@playwright/test";
import { API_BASE } from "./env";
import {
  apiToken,
  confirmItsYou,
  joinWorkspace,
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

/**
 * Slice 10.3: an access request arrives in a chat channel as a sentence, and
 * its link opens the review page in the right workspace, whatever workspace
 * the reviewer was in.
 */
test("an access request in Slack links to its review", async ({ page, request }) => {
  const hook = await receiver();
  try {
    const owner = await registerUser(request);
    const ws = await seedWorkspace(request, owner, "Chat Co");
    const vault = await seedVault(request, owner, ws, "Production");
    await seedWorkspace(request, owner, "Elsewhere Co");
    const member = await joinWorkspace(request, owner, ws, "member");
    await signInForFeatureTest(page, owner);

    await page.goto(`/settings/webhooks?workspace=${ws}`);
    await expect(page).toHaveURL(/\/settings\/webhooks$/);
    await page.getByRole("button", { name: "New webhook" }).click();
    const form = page.getByRole("dialog");
    await form.getByLabel("Name", { exact: true }).fill("Ops channel");
    await form.getByLabel("Sent as").selectOption({ label: "Slack" });
    await form.getByLabel("URL", { exact: true }).fill(hook.url);
    await form.getByLabel("Access requested").check();
    await form.getByRole("button", { name: "Create webhook" }).click();
    await confirmItsYou(page, owner);
    // No signing secret to show: straight to its page.
    await expect(page.getByRole("heading", { name: "Ops channel" })).toBeVisible();
    await expect(page.getByText("Requests are signed.")).toHaveCount(0);

    // Elsewhere when the message comes.
    await page.getByRole("button", { name: /Chat Co/ }).click();
    await page.getByRole("menuitem", { name: /Elsewhere Co/ }).click();
    await expect(page.getByRole("button", { name: /Elsewhere Co/ })).toBeVisible();

    const asked = await request.post(`${API_BASE}/access-requests`, {
      data: { vaultId: vault, message: "Paged for the outage" },
      headers: { Authorization: `Bearer ${await apiToken(request, member)}`, "X-Workspace-ID": ws },
    });
    expect(asked.status(), await asked.text()).toBe(201);
    await expect.poll(() => hook.got.length, { timeout: 15_000 }).toBe(1);
    const { text } = JSON.parse((hook.got[0] as Received).body) as { text: string };
    expect(text).toContain(`*${member}* asked for access to the vault *Production*`);
    expect(text).toContain("> Paged for the outage");

    const link = /<([^|]+)\|Review the request>/.exec(text)?.[1];
    await page.goto(link as string);
    await expect(page.getByText("Paged for the outage")).toBeVisible();
    await expect(page.getByRole("button", { name: /Chat Co/ })).toBeVisible();
  } finally {
    await hook.close();
  }
});
