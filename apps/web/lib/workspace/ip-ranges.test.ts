import { describe, expect, it } from "vitest";
import { addRange, parseRanges } from "./ip-ranges";

describe("IP ranges (Slice 12.3)", () => {
  it("reads lines, commas and spaces", () => {
    expect(parseRanges(" 203.0.113.0/24\n\n198.51.100.4, 2001:db8::/32 ")).toEqual([
      "203.0.113.0/24",
      "198.51.100.4",
      "2001:db8::/32",
    ]);
    expect(parseRanges("  \n")).toEqual([]);
  });
  it("adds an address once", () => {
    expect(addRange("", "198.51.100.4")).toBe("198.51.100.4");
    expect(addRange("10.0.0.0/8\n198.51.100.4", "198.51.100.4")).toBe("10.0.0.0/8\n198.51.100.4");
    // As the server writes it back.
    expect(addRange("198.51.100.4/32", "198.51.100.4")).toBe("198.51.100.4/32");
  });
});
