import { readdirSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { isAuthPath, isProtectedRoute, protectedRoutes } from "./routes";

/**
 * The top-level routes under app/(app), the signed-in part of the app. Route
 * groups ("(x)"), private folders ("_x") and files are not routes.
 */
function appRoutes(): string[] {
  const dir = path.resolve(__dirname, "../../app/(app)");
  return readdirSync(dir, { withFileTypes: true })
    .filter((e) => e.isDirectory() && !e.name.startsWith("(") && !e.name.startsWith("_"))
    .map((e) => "/" + e.name)
    .sort();
}

describe("protected routes", () => {
  it("covers every route in app/(app)", () => {
    const routes = appRoutes();
    expect(routes.length).toBeGreaterThan(0);
    for (const route of routes) {
      expect(isProtectedRoute(route), `${route} must be in protectedRoutes`).toBe(true);
    }
  });

  it("lists no route that doesn't exist", () => {
    expect([...protectedRoutes].sort()).toEqual(appRoutes());
  });

  it("matches nested paths but not look-alike prefixes", () => {
    expect(isProtectedRoute("/access")).toBe(true);
    expect(isProtectedRoute("/vaults/abc")).toBe(true);
    expect(isProtectedRoute("/accessories")).toBe(false);
    expect(isProtectedRoute("/share/abc")).toBe(false);
  });

  it("knows the auth pages", () => {
    expect(isAuthPath("/signin")).toBe(true);
    expect(isAuthPath("/signup/x")).toBe(true);
    expect(isAuthPath("/signing")).toBe(false);
  });
});
