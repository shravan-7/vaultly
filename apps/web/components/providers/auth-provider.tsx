"use client";

import { useEffect } from "react";
import { useAuthStore } from "@/app/store/auth";
import { apiClient } from "@/app/services/api-client";

export function AuthProvider({ children }: { children: React.ReactNode }) {
  const accessToken = useAuthStore((state) => state.accessToken);

  // Update API client with access token
  useEffect(() => {
    const token = accessToken || getCookie("vaultly_access_token");
    if (token) {
      apiClient.defaults.headers.common["Authorization"] = `Bearer ${token}`;
    } else {
      delete apiClient.defaults.headers.common["Authorization"];
    }
  }, [accessToken]);

  return <>{children}</>;
}

function getCookie(name: string): string | undefined {
  if (typeof document === "undefined") return undefined;
  const value = `; ${document.cookie}`;
  const parts = value.split(`; ${name}=`);
  if (parts.length === 2) return parts.pop()?.split(";")?.[0];
  return undefined;
}
