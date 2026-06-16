import type { User } from "../entities/user";

/**
 * Zustand auth store state and actions.
 */
export interface AuthState {
  /** Currently authenticated user, if any. */
  user: User | null;
  /** JWT access token stored in memory (not persisted). */
  accessToken: string | null;
  /** Whether a user is currently authenticated. */
  isAuthenticated: boolean;
  /** Set both access token and user after successful login. */
  setAuth: (accessToken: string, user: User) => void;
  /** Clear auth state (logout). */
  clearAuth: () => void;
  /** Update only the access token (after refresh). */
  setAccessToken: (token: string) => void;
}
