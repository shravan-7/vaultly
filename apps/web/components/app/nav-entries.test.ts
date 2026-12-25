import { describe, expect, it } from "vitest";
import { AREAS, areaOf, isCurrentPath } from "./nav-entries";

describe("areaOf", () => {
  it("knows every page of an area, and what's below it", () => {
    for (const area of AREAS) {
      for (const { href } of area.entries) expect(areaOf(href)).toBe(area);
    }
    expect(areaOf("/audit-log/known")?.label).toBe("Review");
  });

  it("leaves a vault's own pages out, though Expiring's address is below theirs", () => {
    expect(areaOf("/vaults/7091eb19-a09c-4864-9a76-283571523236")).toBeUndefined();
    expect(areaOf("/vaults")).toBeUndefined();
    expect(isCurrentPath("/vaults/expiring", "/vaults")).toBe(false);
  });
});
