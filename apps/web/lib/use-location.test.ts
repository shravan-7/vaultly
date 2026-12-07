import { describe, expect, it } from "vitest";
import { safeNextPath } from "./use-location";

const ORIGIN = "https://app.vaultly.test";
const at = (search: string) => ({ search, origin: ORIGIN }) as Location;
const next = (value: string) => safeNextPath(at(`?next=${encodeURIComponent(value)}`));

// ?next= only ever leads back into Vaultly: no open redirect (Slice 2.5).
describe("safeNextPath", () => {
  it("accepts a same-site path", () => {
    expect(next("/invite")).toBe("/invite");
    expect(next("/vaults/abc?x=1")).toBe("/vaults/abc?x=1");
  });

  it("refuses anything that could leave the site", () => {
    for (const value of [
      "//evil.test",
      "https://evil.test",
      "/\\evil.test",
      "/\t/evil.test",
      "/\n/evil.test",
      "/\r/evil.test",
      "/..//evil.test",
      "/.//evil.test",
      "/a/../..//evil.test",
      "evil",
      "javascript:alert(1)",
    ]) {
      expect(next(value), JSON.stringify(value)).toBeNull();
    }
    expect(safeNextPath(at(""))).toBeNull();
  });
});
