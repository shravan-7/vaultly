"use client";

import { useEffect } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { SessionProvider } from "@/lib/auth";
import { registerWorkspaceInterceptor } from "@/lib/workspace/resolve";
import { queryClient } from "@/lib/query-client";
import { apiClient } from "@/services/api-client";

/**
 * Client-side providers and one-time wiring:
 * - SessionProvider: auth interceptors (token attach, 401 recovery)
 * - QueryClientProvider: shared React Query cache
 * - Workspace interceptor: attaches the effective X-Workspace-ID header
 */
export function ClientRoot({ children }: { children: React.ReactNode }) {
  useEffect(() => {
    registerWorkspaceInterceptor(apiClient);
  }, []);

  return (
    <SessionProvider>
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    </SessionProvider>
  );
}
