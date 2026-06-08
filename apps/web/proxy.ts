import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";

const authPaths = ["/signin", "/signup"];

// Protected routes that require authentication
const protectedRoutes = [
  "/dashboard",
  "/vaults",
  "/audit-log",
  "/access-requests",
  "/settings",
];

export async function proxy(request: NextRequest) {
  const { pathname } = request.nextUrl;

  // Check if the path is for auth pages (signin/signup)
  const isAuthPath = authPaths.some(
    (path) => pathname === path || pathname.startsWith(path + "/")
  );

  // Check if accessing protected routes
  const isProtectedRoute = protectedRoutes.some(
    (route) => pathname === route || pathname.startsWith(route + "/")
  );

  // Check for refresh token cookie (set by backend on signin)
  // This is our primary authentication check
  const hasRefreshCookie = request.cookies.has("vaultly_refresh");

  // Redirect authenticated users away from auth pages
  if (isAuthPath && hasRefreshCookie) {
    return NextResponse.redirect(new URL("/dashboard", request.url));
  }

  // Redirect unauthenticated users from protected routes
  if (isProtectedRoute && !hasRefreshCookie && !isAuthPath) {
    const loginUrl = new URL("/signin", request.url);
    loginUrl.searchParams.set("redirect", pathname);
    return NextResponse.redirect(loginUrl);
  }

  // Let all other requests pass through
  // Client-side code will handle API authentication with access token from memory
  return NextResponse.next();
}

export const config = {
  matcher: [
    "/((?!_next/static|_next/image|favicon.ico|.*\\.(?:svg|png|jpg|jpeg|gif|webp)$).*)",
  ],
};
