import { create } from "zustand";
import { persist, createJSONStorage } from "zustand/middleware";

export interface User {
  id: string;
  email: string;
  fullName: string;
  emailVerified: boolean;
}

interface AuthState {
  user: User | null;
  accessToken: string | null;
  isAuthenticated: boolean;
  setAuth: (accessToken: string, user: User) => void;
  clearAuth: () => void;
  setAccessToken: (token: string) => void;
}

// Access token is stored in memory only (Zustand) per SECURITY.md §3.1
// The cookie is only set by server-side proxy for middleware access - not client-side
// Client-side requests use the in-memory token from Zustand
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
        // Note: refresh token cookie is HttpOnly, cleared by backend on logout
        // We can't clear it from client-side JS, but it will be cleared on next logout call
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
      storage: createJSONStorage(() => ({
        getItem: () => null,
        setItem: () => {},
        removeItem: () => {},
      })),
      partialize: (state) => ({
        user: state.user,
        isAuthenticated: state.isAuthenticated,
        // Never persist accessToken - keep in memory only
      }),
    }
  )
);
