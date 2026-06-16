import { create } from "zustand";
import { persist, createJSONStorage } from "zustand/middleware";
import type { AuthState } from "@/types";

const clearAccessTokenCookie = () => {
  if (typeof document === "undefined") return;
  document.cookie = "vaultly_access_token=; path=/; max-age=0; SameSite=Strict";
};

export const useAuthStore = create<AuthState>()(
  persist(
    (set) => ({
      user: null,
      accessToken: null,
      isAuthenticated: false,
      setAuth: (accessToken, user) => {
        set({
          accessToken,
          user,
          isAuthenticated: true,
        });
      },
      clearAuth: () => {
        clearAccessTokenCookie();
        set({
          user: null,
          accessToken: null,
          isAuthenticated: false,
        });
      },
      setAccessToken: (token) => {
        set({ accessToken: token });
      },
    }),
    {
      name: "vaultly-auth",
      storage: createJSONStorage(() => sessionStorage),
      partialize: (state) => ({
        user: state.user,
        isAuthenticated: state.isAuthenticated,
      }),
    },
  ),
);
