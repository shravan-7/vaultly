import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";

const authPaths = ["/login", "/register", "/signin", "/signup"];

export async function proxy(request: NextRequest) {
  const { pathname } = request.nextUrl;

  // Check if the path is for auth pages (login/register)
  const isAuthPath = authPaths.some(
    (path) => pathname === path || pathname.startsWith(path + "/")
  );

  // Check if accessing protected app routes
  const isAppPath = pathname === "/app" || pathname.startsWith("/app/");

  // Check for refresh token cookie (set by backend on login)
  // This is our primary authentication check
  const hasRefreshCookie = request.cookies.has("vaultly_refresh");

  // Redirect authenticated users away from auth pages
  if (isAuthPath && hasRefreshCookie) {
    return NextResponse.redirect(new URL("/app/dashboard", request.url));
  }

  // Redirect unauthenticated users from protected routes
  if (isAppPath && !hasRefreshCookie && !isAuthPath) {
    const loginUrl = new URL("/login", request.url);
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
