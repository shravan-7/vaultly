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
 * - ThemeSync: while no stored choice exists, the page follows the OS
 *   scheme live, not just at paint
 */
export function ClientRoot({ children }: { children: React.ReactNode }) {
  useEffect(() => {
    registerWorkspaceInterceptor(apiClient);
  }, []);

  useEffect(() => {
    const query = window.matchMedia("(prefers-color-scheme: dark)");
    const follow = () => {
      try {
        if (localStorage.getItem("vaultly.theme")) return; // explicit choice stands
      } catch {
        /* private browsing: nothing stored to stand in the way */
      }
      document.documentElement.classList.toggle("dark", query.matches);
    };
    query.addEventListener("change", follow);
    return () => query.removeEventListener("change", follow);
  }, []);

  return (
    <SessionProvider>
      <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
    </SessionProvider>
  );
}
