"use client";

import { AuthProvider } from "./auth-provider";

export function ClientRoot({ children }: { children: React.ReactNode }) {
  return <AuthProvider>{children}</AuthProvider>;
}
