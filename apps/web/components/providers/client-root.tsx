import { useEffect } from "react";
import { QueryClientProvider } from "@tanstack/react-query";
import { queryClient } from "@/lib/query-client";

/**
 * Client-side providers:
 * - QueryClientProvider: shared React Query cache
 * - ThemeSync: while no stored choice exists, the page follows the OS
 *   scheme live, not just at paint
 */
export function ClientRoot({ children }: { children: React.ReactNode }) {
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

  return <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>;
}
