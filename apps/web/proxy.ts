import { NextResponse } from "next/server";
import type { NextRequest } from "next/server";
import { API_BASE_URL } from "@/lib/api-base-url";
import { REFRESH_COOKIE } from "@/lib/auth/constants";
import { isAuthPath, isProtectedRoute } from "@/lib/auth/routes";
import { buildCsp, newNonce } from "@/lib/security/csp";

export async function proxy(request: NextRequest) {
  const { pathname } = request.nextUrl;

  // Check for refresh token cookie (set by backend on signin).
  // This is a presence check only — the cookie is not validated here; the API
  // enforces the real session. It exists to keep protected/auth-route redirects
  // from flickering before the client session hydrates.
  const hasRefreshCookie = request.cookies.has(REFRESH_COOKIE);

  // An instance has no homepage: the root is the way in.
  if (pathname === "/") {
    return NextResponse.redirect(new URL(hasRefreshCookie ? "/dashboard" : "/signin", request.url));
  }

  // Redirect authenticated users away from auth pages
  if (isAuthPath(pathname) && hasRefreshCookie) {
    return NextResponse.redirect(new URL("/dashboard", request.url));
  }

  // Redirect unauthenticated users from protected routes, back to where
  // they were going, query included: sign-in follows a same-site ?next=.
  if (isProtectedRoute(pathname) && !hasRefreshCookie) {
    const loginUrl = new URL("/signin", request.url);
    loginUrl.searchParams.set("next", `${pathname}${request.nextUrl.search}`);
    return NextResponse.redirect(loginUrl);
  }

  // A fresh nonce for this request's CSP (Slice 7.1). Next.js reads it from
  // the request's Content-Security-Policy header and puts it on its own
  // scripts; the root layout reads x-nonce for the theme script.
  const nonce = newNonce();
  const csp = buildCsp({
    nonce,
    apiUrl: API_BASE_URL,
    dev: process.env.NODE_ENV === "development",
  });
  const requestHeaders = new Headers(request.headers);
  requestHeaders.set("x-nonce", nonce);
  requestHeaders.set("Content-Security-Policy", csp);

  // Client-side code handles API authentication with the access token in memory.
  const response = NextResponse.next({ request: { headers: requestHeaders } });
  response.headers.set("Content-Security-Policy", csp);
  return response;
}

export const config = {
  matcher: ["/((?!_next/static|_next/image|favicon.ico|.*\\.(?:svg|png|jpg|jpeg|gif|webp)$).*)"],
};
