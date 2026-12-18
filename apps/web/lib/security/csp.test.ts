import { describe, expect, it } from "vitest";
import { buildCsp, newNonce } from "./csp";

function directives(csp: string): Map<string, string[]> {
  return new Map(
    csp.split("; ").map((d) => {
      const [name = "", ...values] = d.split(" ");
      return [name, values];
    }),
  );
}

describe("buildCsp", () => {
  it("allows scripts only with the nonce, never inline or eval", () => {
    const d = directives(buildCsp({ nonce: "abc", apiUrl: "/api/v1", dev: false }));
    expect(d.get("script-src")).toEqual(["'nonce-abc'", "'strict-dynamic'"]);
    expect(d.get("script-src")).not.toContain("'unsafe-inline'");
    expect(d.get("script-src")).not.toContain("'unsafe-eval'");
  });

  it("allows eval in development only", () => {
    const d = directives(buildCsp({ nonce: "abc", apiUrl: "/api/v1", dev: true }));
    expect(d.get("script-src")).toContain("'unsafe-eval'");
  });

  it("locks down objects, base, forms and framing", () => {
    const d = directives(buildCsp({ nonce: "abc", apiUrl: "/api/v1", dev: false }));
    expect(d.get("object-src")).toEqual(["'none'"]);
    expect(d.get("base-uri")).toEqual(["'none'"]);
    expect(d.get("form-action")).toEqual(["'self'"]);
    expect(d.get("frame-ancestors")).toEqual(["'none'"]);
  });

  it("connects only to its own origin when the API is on it", () => {
    const d = directives(buildCsp({ nonce: "abc", apiUrl: "/api/v1", dev: false }));
    expect(d.get("connect-src")).toEqual(["'self'"]);
  });

  it("adds the API's origin, and only its origin, when it lives elsewhere", () => {
    const d = directives(
      buildCsp({ nonce: "abc", apiUrl: "https://api.example.com/api/v1", dev: false }),
    );
    expect(d.get("connect-src")).toEqual(["'self'", "https://api.example.com"]);
  });
});

describe("newNonce", () => {
  it("is fresh each time and carries 128 bits", () => {
    const a = newNonce();
    expect(a).not.toEqual(newNonce());
    expect(atob(a)).toHaveLength(16);
  });
});
