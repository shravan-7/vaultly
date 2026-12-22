import { describe, expect, it } from "vitest";
import { DEFAULT_SOURCE_URL, resolveSourceUrl } from "./site";

describe("resolveSourceUrl", () => {
  it("keeps an http(s) URL", () => {
    expect(resolveSourceUrl("https://git.example.com/me/vaultly")).toBe(
      "https://git.example.com/me/vaultly",
    );
  });
  it.each([undefined, "", "not a url", "javascript:alert(1)", "ftp://example.com/x"])(
    "falls back to the project for %s",
    (raw) => {
      expect(resolveSourceUrl(raw)).toBe(DEFAULT_SOURCE_URL);
    },
  );
});
