import { QueryClient } from "@tanstack/react-query";
import { beforeEach, expect, test } from "vitest";
import { refreshAll, refreshTopics } from "./topics";

let client: QueryClient;
const KEYS = {
  vaults: ["ws", "w1", "vaults", "list", ""],
  detail: ["ws", "w1", "vaults", "detail", "v1", "secrets", {}],
  otherWorkspace: ["ws", "w2", "vaults", "list", ""],
  webhooks: ["ws", "w1", "webhooks"],
  audit: ["ws", "w1", "audit", {}],
  auditReadingBack: ["ws", "w1", "audit", { action: "x" }],
  workspaces: ["workspaces"],
  notifications: ["me", "notifications", 10],
  me: ["me"],
};
const stale = () =>
  Object.entries(KEYS)
    .filter(([, key]) => client.getQueryState(key)?.isInvalidated)
    .map(([name]) => name);

beforeEach(() => {
  client = new QueryClient();
  for (const key of Object.values(KEYS)) client.setQueryData(key, {});
  client.setQueryData(KEYS.audit, { pages: [{}], pageParams: [""] });
  client.setQueryData(KEYS.auditReadingBack, { pages: [{}, {}], pageParams: ["", "x"] });
});

test("only what the topics are about, in their workspace", () => {
  refreshTopics(client, "w1", ["vaults"]);
  expect(stale()).toEqual(["vaults", "detail", "workspaces"]);
});

test("new audit entries don't move the ones someone scrolled to", () => {
  refreshTopics(client, "w1", ["audit"]);
  expect(stale()).toEqual(["audit"]);
});

test("notifications and the workspace list aren't a workspace's", () => {
  refreshTopics(client, "w1", ["notifications", "workspace"]);
  expect(stale()).toEqual(["workspaces", "notifications"]);
});

test("a topic from a later version is nothing to it", () => {
  refreshTopics(client, "w1", ["teleportation"]);
  expect(stale()).toEqual([]);
});

test("after a gap, everything in the workspace", () => {
  refreshAll(client, "w1");
  expect(stale()).toEqual(["vaults", "detail", "webhooks", "audit", "workspaces", "notifications"]);
});

test("a page's first stream leaves alone what the page has just loaded", () => {
  client.setQueryData(KEYS.webhooks, {}, { updatedAt: Date.now() - 5_000 });
  refreshAll(client, "w1", 2_000);
  expect(stale()).toEqual(["webhooks"]);
});
