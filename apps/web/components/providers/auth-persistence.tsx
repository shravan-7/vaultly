"use client";

import { useSilentRefresh } from "@/hooks/use-silent-refresh";

/**
 * AuthPersistence - Handles silent token refresh on app mount
 *
 * This client component wraps the app content and ensures that on page refresh,
 * the access token is silently renewed using the refresh token cookie.
 *
 * This maintains the security model (access token in memory only) while
 * providing a seamless user experience.
 *
 * @see apps/web/hooks/use-silent-refresh.ts - Silent refresh logic
 * @see apps/web/lib/auth-store.ts - Memory-only token storage
 */
export function AuthPersistence({ children }: { children: React.ReactNode }) {
  useSilentRefresh();
  return <>{children}</>;
}
