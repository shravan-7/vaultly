import { describe, expect, it } from "vitest";
import type { AuditEntry } from "@/types";
import { actionLabel, describeEntry, resourceHref } from "./describe";

const entry = (
  action: string,
  metadata: Record<string, unknown>,
  extra: Partial<AuditEntry> = {},
) =>
  ({
    id: "e1",
    actorId: "u1",
    actorEmail: "ada@example.com",
    action,
    resourceType: "service_account",
    resourceId: "sa1",
    resourceLabel: "CI deploy",
    ipAddress: "",
    userAgent: "",
    metadata,
    createdAt: "2026-12-18T10:00:00Z",
    ...extra,
  }) satisfies AuditEntry;

it("says where a workspace may now be used from (Slice 12.3)", () => {
  expect(
    describeEntry(
      entry("workspace.ip_allowlist_changed", {
        to: { people: ["203.0.113.0/24"], serviceAccounts: [] },
      }),
    ),
  ).toBe("people: 203.0.113.0/24 · service accounts: anywhere");
});

describe("service account entries (Slice 8.1)", () => {
  it("describes each action from its metadata", () => {
    expect(describeEntry(entry("service_account.created", { role: "reader" }))).toBe("as reader");
    expect(
      describeEntry(entry("service_account.role_changed", { from: "reader", to: "member" })),
    ).toBe("reader → member");
    expect(
      describeEntry(entry("service_account.deleted", { revokedTokens: 1, revokedVaultGrants: 2 })),
    ).toBe("1 token and 2 vault grants ended");
    expect(describeEntry(entry("service_account.token_created", { tokenName: "GHA" }))).toBe(
      "token “GHA” · no expiry",
    );
    expect(describeEntry(entry("service_account.token_revoked", { tokenName: "GHA" }))).toBe(
      "token “GHA”",
    );
  });

  it("says when a token read a single field", () => {
    const viewed = (m: Record<string, unknown>) =>
      describeEntry(entry("secret.viewed", m, { resourceType: "secret" }));
    expect(viewed({ version: 3, field: "password" })).toBe("opened v3 · password only");
    expect(viewed({ version: 3 })).toBe("opened v3");
  });

  it("links to the account unless it was deleted", () => {
    expect(resourceHref(entry("service_account.created", {}))).toBe(
      "/settings/service-accounts/sa1",
    );
    expect(resourceHref(entry("service_account.deleted", {}))).toBeNull();
  });
});

describe("group entries (ADR-090)", () => {
  const group = (action: string, metadata: Record<string, unknown> = {}) =>
    entry(action, metadata, { resourceType: "group", resourceId: "g1", resourceLabel: "Backend" });

  it("describes each action from its metadata", () => {
    expect(describeEntry(group("group.member_added", { email: "a@b.c" }))).toBe("added a@b.c");
    expect(
      describeEntry(group("group.vault_removed", { vaultName: "Prod", revokedShareLinks: 2 })),
    ).toBe("closed the vault “Prod” to it · 2 share links revoked");
    expect(describeEntry(group("group.deleted", { members: 1, revokedShareLinks: 0 }))).toBe(
      "1 person was in it",
    );
  });

  it("links to the group unless it was deleted", () => {
    expect(resourceHref(group("group.renamed"))).toBe("/settings/groups/g1");
    expect(resourceHref(group("group.deleted"))).toBeNull();
  });
});

describe("actionLabel", () => {
  it("says a code in words", () => {
    expect(actionLabel("vault.access_granted")).toBe("Vault access granted");
    expect(actionLabel("workspace.ip_allowlist_changed")).toBe("Workspace IP allowlist changed");
  });
});

it("names the vaults an invite opens", () => {
  const invited = { email: "new@example.com", role: "member", vaults: ["Production", "Staging"] };
  expect(describeEntry(entry("member.invited", invited))).toBe(
    "new@example.com as member · opens Production, Staging",
  );
});
