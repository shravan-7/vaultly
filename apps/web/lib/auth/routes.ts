/**
 * The top-level addresses of the signed-in part of the app. Losing the session
 * on one of them leads to sign-in; any other page stays. app/router.test.tsx
 * holds the list against the routes.
 */
export const protectedRoutes = [
  "/access",
  "/access-requests",
  "/admin",
  "/audit-log",
  "/dashboard",
  "/device",
  "/settings",
  "/share-links",
  "/secret-health",
  "/secrets",
  "/trash",
  "/vaults",
  "/workspaces",
];

function matches(pathname: string, route: string): boolean {
  return pathname === route || pathname.startsWith(route + "/");
}

export function isProtectedRoute(pathname: string): boolean {
  return protectedRoutes.some((r) => matches(pathname, r));
}
