import { describe, expect, it } from "vitest";
import { isProtectedRoute, protectedRoutes } from "@/lib/auth/routes";
import { router } from "./router";

/** The top-level addresses under a layout, "/settings" for "/settings/members" too. */
function topLevel(layout: string): string[] {
  const paths = Object.values(router.routesById)
    .filter((route) => route.id.startsWith(`${layout}/`))
    .map((route) => `/${route.fullPath.split("/")[1] ?? ""}`);
  return [...new Set(paths)].sort();
}

describe("the routes", () => {
  it("are listed as needing a session when they do, and only then", () => {
    expect([...protectedRoutes].sort()).toEqual(topLevel("/app"));
    for (const route of [...topLevel("/public"), ...topLevel("/auth")])
      expect(isProtectedRoute(route), route).toBe(false);
  });

  it("match nested addresses, not look-alikes", () => {
    expect(isProtectedRoute("/vaults/abc")).toBe(true);
    expect(isProtectedRoute("/accessories")).toBe(false);
  });

  it("send no referrer where a token is in the address", async () => {
    const pages = [...topLevel("/public"), "/reset-password"];
    for (const path of pages) {
      const route = Object.values(router.routesById).find((r) => r.fullPath === path);
      const head = await route?.options.head?.({} as never);
      expect(head?.meta, path).toContainEqual({ name: "referrer", content: "no-referrer" });
    }
  });
});
