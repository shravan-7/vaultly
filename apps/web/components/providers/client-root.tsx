"use client";

import { SessionProvider } from "@/lib/auth";

export function ClientRoot({ children }: { children: React.ReactNode }) {
  return <SessionProvider>{children}</SessionProvider>;
}
