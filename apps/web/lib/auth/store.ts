import { create } from "zustand";
import { persist, createJSONStorage } from "zustand/middleware";
import type { User } from "@/types";

/**
 * Internal session store.
 *
 * This is an implementation detail of the auth module — consumers use
 * `useSession()`, never this store directly. Only `user` and
 * `isAuthenticated` are persisted (to `sessionStorage`) so the UI can render
 * the signed-in chrome immediately after a reload; the access token is always
 * re-acquired (lazily, by the request interceptor) and never hits storage.
 */
interface AuthState {
  user: User | null;
  accessToken: string | null;
  isAuthenticated: boolean;
  setSession: (accessToken: string, user: User) => void;
  clearSession: () => void;
  setAccessToken: (token: string) => void;
}

export const authStore = create<AuthState>()(
  persist(
    (set) => ({
      user: null,
      accessToken: null,
      isAuthenticated: false,
      setSession: (accessToken, user) => set({ accessToken, user, isAuthenticated: true }),
      clearSession: () => set({ user: null, accessToken: null, isAuthenticated: false }),
      setAccessToken: (token) => set({ accessToken: token }),
    }),
    {
      name: "vaultly-auth",
      storage: createJSONStorage(() => sessionStorage),
      partialize: (state) => ({ user: state.user, isAuthenticated: state.isAuthenticated }),
    },
  ),
);
