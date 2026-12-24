import { describe, expect, it } from "vitest";
import type { VaultGrant } from "@/types";
import { openVaults, revokedText } from "./grants";

const grant = (vaultId: string, expiresAt: string | null, group?: string) => ({
  userId: "u",
  email: "u@example.com",
  fullName: "U",
  avatarUrl: null,
  role: "member" as VaultGrant["role"],
  grantedBy: "o",
  grantedByEmail: "o@example.com",
  grantedAt: "2026-12-01T00:00:00Z",
  vaultId,
  vaultName: vaultId.toUpperCase(),
  expiresAt,
  group: group ? { id: group, name: group } : null,
});

describe("openVaults", () => {
  it("shows a vault once, until the last grant ends", () => {
    const soon = "2026-12-25T00:00:00Z";
    const later = "2027-01-25T00:00:00Z";
    expect(
      openVaults([
        grant("a", soon),
        grant("a", null, "Backend"),
        grant("b", later),
        grant("c", soon),
        grant("c", later),
      ]).map((v) => [v.vaultId, v.expiresAt, v.groups]),
    ).toEqual([
      ["a", null, ["Backend"]],
      ["b", later, []],
      ["c", later, []],
    ]);
  });
});

describe("revokedText", () => {
  it("says when a group still opens the vault", () => {
    expect(revokedText("Ada", "Prod", [])).toMatch(/can no longer open Prod/);
    expect(revokedText("Ada", "Prod", ["Backend", "Ops"])).toBe(
      "Ada can still open Prod through Backend, Ops.",
    );
  });
});
