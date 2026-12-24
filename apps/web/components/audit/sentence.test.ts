import { describe, expect, it } from "vitest";
import { AUDIT_ACTIONS, AUDIT_RESOURCE_TYPES, type AuditEntry } from "@/types";
import { KINDS, sentence } from "./sentence";

const entry = (action: string, metadata: Record<string, unknown> = {}): AuditEntry => ({
  id: "e1",
  actorId: "u1",
  actorEmail: "ada@example.com",
  action,
  resourceType: "secret",
  resourceId: "s1",
  resourceLabel: "Postgres",
  ipAddress: "",
  userAgent: "",
  metadata,
  createdAt: "2026-12-18T10:00:00Z",
});
const said = (e: AuditEntry) => {
  const s = sentence(e);
  return `${s.before} ${s.names ? e.resourceLabel : ""}${s.after}`.trim();
};

describe("audit entries in words", () => {
  it("has words for every action and kind there is", () => {
    for (const action of AUDIT_ACTIONS.flatMap((g) => g.actions)) {
      expect(sentence(entry(action)).before, action).toMatch(/^[a-z]/);
    }
    for (const kind of AUDIT_RESOURCE_TYPES) expect(KINDS[kind]).toBeTruthy();
  });

  it("puts what it was done to where it belongs", () => {
    expect(said(entry("secret.deleted"))).toBe("moved Postgres to the trash");
    expect(said(entry("vault.access_granted", { email: "jo@example.com" }))).toBe(
      "let jo@example.com open Postgres for good",
    );
    expect(said(entry("member.left"))).toBe("left the workspace");
  });

  it("never reads a chosen name as part of the sentence", () => {
    expect(said(entry("group.vault_added", { vaultName: "{it}" }))).toBe(
      "opened the vault {it} to the group Postgres",
    );
    expect(said(entry("vault.access_granted", { email: "{it}@example.com" }))).toBe(
      "let {it}@example.com open Postgres for good",
    );
  });

  it("adds only what the sentence leaves out", () => {
    expect(sentence(entry("secret.viewed", { version: 3, field: "password" })).detail).toBe(
      "v3 · password only",
    );
    expect(sentence(entry("access.approved", { email: "jo@example.com" })).detail).toBe("");
  });

  it("still names an action it doesn't know", () => {
    expect(said(entry("robot.waved"))).toBe("Robot waved: Postgres");
  });
});
