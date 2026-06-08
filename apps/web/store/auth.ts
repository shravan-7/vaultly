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
    }
  )
);
