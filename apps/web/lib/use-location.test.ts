import { describe, expect, it } from "vitest";
import { safeNextPath } from "./use-location";

const at = (search: string) => ({ search }) as Location;

// ?next= only ever leads back into Vaultly: no open redirect (Slice 2.5).
describe("safeNextPath", () => {
  it("accepts a same-site path", () => {
    expect(safeNextPath(at("?next=/invite"))).toBe("/invite");
    expect(safeNextPath(at("?next=%2Fvaults%2Fabc"))).toBe("/vaults/abc");
  });

  it("refuses anything that could leave the site", () => {
    for (const next of [
      "//evil.test",
      "https://evil.test",
      "/\\evil.test",
      "evil",
      "javascript:alert(1)",
    ]) {
      expect(safeNextPath(at(`?next=${encodeURIComponent(next)}`)), next).toBeNull();
    }
    expect(safeNextPath(at(""))).toBeNull();
  });
});
