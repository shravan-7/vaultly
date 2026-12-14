import { describe, expect, it } from "vitest";
import { DEFAULT_SOURCE_URL, DEFAULT_WEB_URL, resolveSourceUrl, resolveWebUrl } from "./site";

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

describe("resolveWebUrl", () => {
  it("returns the origin, without a trailing slash or path", () => {
    expect(resolveWebUrl("https://vault.example.com/")).toBe("https://vault.example.com");
    expect(resolveWebUrl(" https://vault.example.com:8443/app ")).toBe(
      "https://vault.example.com:8443",
    );
  });
  it.each([undefined, "", "vault.example.com", "javascript:alert(1)"])(
    "falls back to localhost for %s",
    (raw) => {
      expect(resolveWebUrl(raw)).toBe(DEFAULT_WEB_URL);
    },
  );
});
