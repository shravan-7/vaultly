import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import { ROLE_PERMISSIONS, can } from "./permissions";

// The API writes its matrix here (internal/service/permissions_test.go).
const apiMatrixPath = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  "../../../api/internal/service/testdata/permissions.json",
);

describe("permission matrix", () => {
  it("matches the API's, role for role", () => {
    const api = JSON.parse(readFileSync(apiMatrixPath, "utf8")) as Record<string, string[]>;
    expect(Object.keys(ROLE_PERMISSIONS).sort()).toEqual(Object.keys(api).sort());
    for (const [role, permissions] of Object.entries(ROLE_PERMISSIONS)) {
      expect([...permissions].sort(), role).toEqual([...(api[role] ?? [])].sort());
    }
  });

  it("hides everything until the role is known", () => {
    expect(can(undefined, "view")).toBe(false);
    expect(can(null, "view")).toBe(false);
  });

  it("keeps values from viewers", () => {
    expect(can("viewer", "view")).toBe(true);
    expect(can("viewer", "reveal_secrets")).toBe(false);
    expect(can("member", "reveal_secrets")).toBe(true);
    expect(can("member", "trash_secrets")).toBe(false);
    expect(can("admin", "manage_workspace")).toBe(false);
    expect(can("owner", "manage_workspace")).toBe(true);
  });
});
