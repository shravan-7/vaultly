/**
 * Which paths the proxy guards. Kept apart from proxy.ts so a test can hold
 * the list against the app's routes (Slice 7.1).
 */

/** Sign-in and sign-up: a signed-in visitor is sent on to the dashboard. */
const authPaths = ["/signin", "/signup"];

/**
 * Every top-level route in `app/(app)`. A signed-out visitor is sent to
 * sign-in. routes.test.ts fails when a route there is missing here.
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

export function isAuthPath(pathname: string): boolean {
  return authPaths.some((p) => matches(pathname, p));
}

export function isProtectedRoute(pathname: string): boolean {
  return protectedRoutes.some((r) => matches(pathname, r));
}
